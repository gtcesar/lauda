// Package pack reads and writes the ZIP package of documents (.docx and .odt).
//
// The rule is to preserve: a part that was not changed is copied still
// compressed, byte for byte, without being decompressed and compressed again.
package pack

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"strings"

	"github.com/gtcesar/lauda/internal/xmltree"
)

var (
	// ErrNotZip: the file is not a ZIP (for example an old .doc, or a
	// password protected .docx, which is stored in another format).
	ErrNotZip = errors.New("lauda: not a valid zip package")
	// ErrTooLarge: the package went over one of the safety limits.
	ErrTooLarge = errors.New("lauda: package exceeds a safety limit")
	// ErrUnsafeName: a file name that could escape the package, or a repeated one.
	ErrUnsafeName = errors.New("lauda: unsafe file name in the package")
	// ErrPartNotFound: the requested part does not exist.
	ErrPartNotFound = errors.New("lauda: part not found in the package")
)

// Limits protects against files built to exhaust memory ("zip bomb").
// A zero field means the default value.
type Limits struct {
	MaxPackageSize int64 // size of the .docx or .odt file
	MaxPartSize    int64 // one part, decompressed
	MaxTotalSize   int64 // all parts, decompressed
	MaxEntries     int   // number of files
	MaxRatio       int64 // decompressed divided by compressed
}

// DefaultLimits leaves plenty of room for documents with many photos.
func DefaultLimits() Limits {
	return Limits{
		MaxPackageSize: 200 << 20,
		MaxPartSize:    200 << 20,
		MaxTotalSize:   500 << 20,
		MaxEntries:     10_000,
		MaxRatio:       200,
	}
}

// Parts that compress a lot are a risk only when they are large: a long table of
// similar rows reaches hundreds to one in a few megabytes, as the documents this
// library writes do. The ratio only applies above this.
const ratioFloor = 16 << 20

func (l Limits) withDefaults() Limits {
	d := DefaultLimits()
	if l.MaxPackageSize <= 0 {
		l.MaxPackageSize = d.MaxPackageSize
	}
	if l.MaxPartSize <= 0 {
		l.MaxPartSize = d.MaxPartSize
	}
	if l.MaxTotalSize <= 0 {
		l.MaxTotalSize = d.MaxTotalSize
	}
	if l.MaxEntries <= 0 {
		l.MaxEntries = d.MaxEntries
	}
	if l.MaxRatio <= 0 {
		l.MaxRatio = d.MaxRatio
	}
	return l
}

// entry is one file of the package: either still the original, or new content.
type entry struct {
	name    string
	source  *zip.File // original; nil if the part is new or was replaced
	content []byte    // used when source is nil

	// Only for index files, see index.go.
	tree   *xmltree.Document // parsed form, kept while editing
	edited bool              // the tree is ahead of the content
	links  *links            // relationships already read
	listed map[string]bool   // paths the manifest declares
}

// Package is the open package, in the original file order.
type Package struct {
	entries []*entry
	byName  map[string]*entry // by name in lower case: no two differ only in case
	limits  Limits
	fold    bool // names do not tell upper from lower case
}

// FoldNames makes the package find parts whatever the case of their names, as
// .docx requires. No two names differ only in case: Open refuses that.
func (p *Package) FoldNames() { p.fold = true }

// Name returns a part name as the package spells it, or the name given if there
// is no such part.
func (p *Package) Name(name string) string {
	if e := p.find(name); e != nil {
		return e.name
	}
	return name
}

// New returns an empty package, to build a document from scratch.
func New() *Package { return &Package{limits: DefaultLimits()} }

// Open reads a whole package into memory.
func Open(data []byte, limits Limits) (*Package, error) {
	limits = limits.withDefaults()
	if int64(len(data)) > limits.MaxPackageSize {
		return nil, fmt.Errorf("%w: file of %d bytes", ErrTooLarge, len(data))
	}
	// Our own copy: the caller may reuse their slice.
	data = bytes.Clone(data)
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) {
		return nil, fmt.Errorf("%w: %w", ErrNotZip, err)
	}
	if len(reader.File) > limits.MaxEntries {
		return nil, fmt.Errorf("%w: %d files", ErrTooLarge, len(reader.File))
	}

	p := &Package{limits: limits}
	seen := map[string]bool{}
	var total int64
	for _, file := range reader.File {
		if !safeName(file.Name) {
			return nil, fmt.Errorf("%w: %q", ErrUnsafeName, file.Name)
		}
		// In .docx, upper and lower case count as the same name.
		key := strings.ToLower(file.Name)
		if seen[key] {
			return nil, fmt.Errorf("%w: %q appears twice", ErrUnsafeName, file.Name)
		}
		seen[key] = true

		// The declared size may lie; Go's ZIP reader fails if the content goes past
		// the declared size, so checking the declared value is enough.
		size, packed := file.UncompressedSize64, file.CompressedSize64
		if size > uint64(limits.MaxPartSize) {
			return nil, fmt.Errorf("%w: %q has %d bytes", ErrTooLarge, file.Name, size)
		}
		if size > ratioFloor && size/max(packed, 1) > uint64(limits.MaxRatio) {
			return nil, fmt.Errorf("%w: %q is compressed too much", ErrTooLarge, file.Name)
		}
		if total += int64(size); total > limits.MaxTotalSize {
			return nil, fmt.Errorf("%w: total content", ErrTooLarge)
		}
		p.add(&entry{name: file.Name, source: file})
	}
	return p, nil
}

// safeName rejects absolute paths, "..", backslashes and drive letters.
func safeName(name string) bool {
	if name == "" || strings.HasPrefix(name, "/") || strings.ContainsAny(name, "\\\x00:") {
		return false
	}
	for _, segment := range strings.Split(strings.TrimSuffix(name, "/"), "/") {
		if segment == "" || segment == "." || segment == ".." {
			return false
		}
	}
	return true
}

// Names lists the parts in file order (directory entries left out).
func (p *Package) Names() []string {
	var names []string
	for _, e := range p.entries {
		if !strings.HasSuffix(e.name, "/") {
			names = append(names, e.name)
		}
	}
	return names
}

// add appends a new entry.
func (p *Package) add(e *entry) {
	if p.byName == nil {
		p.byName = map[string]*entry{}
	}
	p.entries = append(p.entries, e)
	p.byName[strings.ToLower(e.name)] = e
}

func (p *Package) find(name string) *entry {
	if e := p.byName[strings.ToLower(name)]; e != nil && (p.fold || e.name == name) {
		return e
	}
	return nil
}

// Taken reports whether a part has this name, whatever the case: a new part
// cannot use it.
func (p *Package) Taken(name string) bool { return p.byName[strings.ToLower(name)] != nil }

// Has reports whether the part exists.
func (p *Package) Has(name string) bool { return p.find(name) != nil }

// Read returns a copy of the decompressed content of a part.
func (p *Package) Read(name string) ([]byte, error) {
	e := p.find(name)
	if e == nil {
		return nil, fmt.Errorf("%w: %q", ErrPartNotFound, name)
	}
	e.sync()
	if e.source == nil {
		return bytes.Clone(e.content), nil
	}
	r, err := e.source.Open()
	if err != nil {
		return nil, fmt.Errorf("%w: %q: %w", ErrNotZip, name, err)
	}
	defer r.Close()
	data, err := io.ReadAll(io.LimitReader(r, p.limits.MaxPartSize+1))
	if err != nil {
		return nil, fmt.Errorf("%w: %q: %w", ErrNotZip, name, err)
	}
	if int64(len(data)) > p.limits.MaxPartSize {
		return nil, fmt.Errorf("%w: %q", ErrTooLarge, name)
	}
	return data, nil
}

// Set replaces the content of a part, or appends the part at the end.
func (p *Package) Set(name string, content []byte) error {
	if !safeName(name) {
		return fmt.Errorf("%w: %q", ErrUnsafeName, name)
	}
	if e := p.find(name); e != nil {
		e.forget()
		e.source, e.content = nil, bytes.Clone(content)
		return nil
	}
	if e := p.byName[strings.ToLower(name)]; e != nil {
		return fmt.Errorf("%w: %q already exists as %q", ErrUnsafeName, name, e.name)
	}
	p.add(&entry{name: name, content: bytes.Clone(content)})
	return nil
}

// mimetypeName is the part OpenDocument requires to come first.
const mimetypeName = "mimetype"

// Write writes the package. If there is a "mimetype", it goes first, with no
// compression and no extra field, as OpenDocument requires.
func (p *Package) Write(w io.Writer) error {
	zw := zip.NewWriter(w)
	if e := p.find(mimetypeName); e != nil {
		if err := p.writeStored(zw, e); err != nil {
			return err
		}
	}
	for _, e := range p.entries {
		if e.name == mimetypeName {
			continue
		}
		e.sync()
		if e.source != nil {
			// Copy carries the already compressed bytes and the original header.
			if err := zw.Copy(e.source); err != nil {
				return fmt.Errorf("copy %q: %w", e.name, err)
			}
			continue
		}
		out, err := zw.Create(e.name)
		if err != nil {
			return fmt.Errorf("create %q: %w", e.name, err)
		}
		if _, err := out.Write(e.content); err != nil {
			return fmt.Errorf("write %q: %w", e.name, err)
		}
	}
	return zw.Close()
}

// writeStored writes without compression. CreateRaw adds no date or extra field,
// so CRC and sizes are computed here.
func (p *Package) writeStored(zw *zip.Writer, e *entry) error {
	data, err := p.Read(e.name)
	if err != nil {
		return err
	}
	out, err := zw.CreateRaw(&zip.FileHeader{
		Name:               e.name,
		Method:             zip.Store,
		CRC32:              crc32.ChecksumIEEE(data),
		CompressedSize64:   uint64(len(data)),
		UncompressedSize64: uint64(len(data)),
	})
	if err != nil {
		return fmt.Errorf("create %q: %w", e.name, err)
	}
	_, err = out.Write(data)
	return err
}
