// Package document has the behaviour .docx and .odt share. Each format keeps a
// Base in its own type and receives the methods listed in Public: it is how Go
// does what a trait would do in other languages.
package document

import (
	"errors"
	"fmt"
	"github.com/gtcesar/lauda/internal/config"
	"github.com/gtcesar/lauda/internal/seal"
	"io"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/pack"
	"github.com/gtcesar/lauda/internal/xmltree"
)

// Base is the common part of an open document.
type Base struct {
	seal.Seal
	Package *pack.Package
	format  lauda.Format
	dialect Dialect
	// How template marks are written.
	delimiters delimiters

	// Parts already parsed. A changed one is written back to the package only
	// when its bytes are needed, so many edits cost a single serialisation.
	trees map[string]*xmltree.Document
	dirty map[string]bool
	err   error    // first problem found while building content
	hooks []func() // work left for the moment of saving

	checks  []func() error         // conditions verified at every save
	removed map[*xmltree.Node]bool // content the caller removed
}

// Configure starts from the defaults and applies each option in order.
func Configure(options []lauda.Option) config.Config {
	settings := config.Config{Limits: lauda.DefaultLimits(), Opening: "${", Closing: "}"}
	for _, option := range options {
		option(&settings)
	}
	return settings
}

// ReadFile loads a file, refusing it before reading if it is over the limit.
func ReadFile(path string, settings config.Config) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	return ReadAt(file, info.Size(), settings)
}

// ReadAt loads size bytes from any random access source.
func ReadAt(r io.ReaderAt, size int64, settings config.Config) ([]byte, error) {
	limit := settings.Limits.MaxPackageSize
	if limit <= 0 {
		limit = lauda.DefaultLimits().MaxPackageSize
	}
	if size < 0 || size > limit {
		return nil, fmt.Errorf("%w: file of %d bytes", lauda.ErrTooLarge, size)
	}
	data := make([]byte, size)
	if _, err := io.ReadFull(io.NewSectionReader(r, 0, size), data); err != nil {
		return nil, fmt.Errorf("read document: %w", err)
	}
	return data, nil
}

// Tree parses a part once and keeps it, so that every edit works on the same tree.
func (b *Base) Tree(name string) (*xmltree.Document, error) {
	name = b.Package.Name(name) // one tree per part, however the name is written
	if tree := b.trees[name]; tree != nil {
		return tree, nil
	}
	data, err := b.Package.Read(name)
	if err != nil {
		return nil, err
	}
	tree, err := xmltree.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if b.trees == nil {
		b.trees, b.dirty = map[string]*xmltree.Document{}, map[string]bool{}
	}
	b.trees[name] = tree
	return tree, nil
}

// Changed marks a parsed part to be written again.
func (b *Base) Changed(name string) { b.dirty[b.Package.Name(name)] = true }

// Fail remembers an error found while building content. The builder methods
// return no error, to keep calls short; Save reports the first one.
func (b *Base) Fail(err error) {
	if b.err == nil {
		b.err = err
	}
}

// Trial runs build and returns what it would have left for Save to report,
// which is not kept: the caller gives up what was built.
func (b *Base) Trial(build func()) (err error) {
	before := b.err
	b.err = nil
	// A defer also runs if build panics.
	defer func() { err, b.err = b.err, before }()
	build()
	return nil
}

// Err returns the first problem found while building content, which Save would
// report; nil if there is none.
func (b *Base) Err() error { return b.err }

// BeforeSave registers work that depends on the whole content, such as the
// entries of a table of contents. It runs before every save, so doing it twice
// must give the same result.
func (b *Base) BeforeSave(work func()) { b.hooks = append(b.hooks, work) }

// Check registers a condition verified at every save. Unlike Fail, its error is
// not kept: the document can be completed and saved again.
func (b *Base) Check(check func() error) { b.checks = append(b.checks, check) }

// flush writes the changed trees back into the package.
func (b *Base) flush() error {
	if b.err == nil {
		for _, work := range b.hooks {
			work()
		}
	}
	if b.err != nil {
		return b.err
	}
	for _, check := range b.checks {
		if err := check(); err != nil {
			return err
		}
	}
	for name := range b.dirty {
		if err := b.Package.Set(name, b.trees[name].Bytes()); err != nil {
			return err
		}
		delete(b.dirty, name)
	}
	return nil
}

// Use tells Base how to read the XML of the format.
func (b *Base) Use(dialect Dialect) { b.dialect = dialect }

// New opens the package. The format package checks its content afterwards.
func New(data []byte, format lauda.Format, settings config.Config) (*Base, error) {
	p, err := pack.Open(data, settings.Limits)
	if err != nil {
		return nil, err
	}
	delimiters, err := newDelimiters(settings.Opening, settings.Closing)
	if err != nil {
		return nil, err
	}
	return &Base{Package: p, format: format, delimiters: delimiters}, nil
}

// Format tells which format the document is in.
func (b *Base) Format() lauda.Format { return b.format }

// Parts lists the files inside the package.
func (b *Base) Parts() []string { return b.Package.Names() }

// Part returns a copy of the content of one file of the package.
func (b *Base) Part(name string) ([]byte, error) {
	if err := b.flush(); err != nil {
		return nil, err
	}
	return b.Package.Read(name)
}

// Save writes the whole package.
func (b *Base) Save(w io.Writer) error {
	if err := b.flush(); err != nil {
		return err
	}
	return b.Package.Write(w)
}

// SaveFile writes to a temporary file in the same folder and then renames it,
// so a failure never leaves a half written document over the previous one. A
// file that already exists keeps its permissions; a new one gets the usual ones.
func (b *Base) SaveFile(path string) (err error) {
	old, statErr := os.Stat(path)
	mode := fs.FileMode(0o666) // reduced by the umask, as for any new file
	switch {
	case statErr == nil:
		mode = 0o600 // private until it takes the permissions of the old one
	case !errors.Is(statErr, fs.ErrNotExist):
		return statErr
	}
	temp, err := createTemp(filepath.Dir(path), mode)
	if err != nil {
		return err
	}
	// A defer runs when the function returns; here it cleans up after an error.
	defer func() {
		if err != nil {
			temp.Close()
			os.Remove(temp.Name())
		}
	}()
	if err = b.Save(temp); err != nil {
		return err
	}
	if statErr == nil {
		if err = temp.Chmod(old.Mode().Perm()); err != nil {
			return err
		}
	}
	if err = temp.Close(); err != nil {
		return err
	}
	return os.Rename(temp.Name(), path)
}

// createTemp is os.CreateTemp with a choice of permissions.
func createTemp(dir string, mode fs.FileMode) (file *os.File, err error) {
	for range 100 {
		name := filepath.Join(dir, fmt.Sprintf(".lauda-%d", rand.Uint64()))
		file, err = os.OpenFile(name, os.O_RDWR|os.O_CREATE|os.O_EXCL, mode)
		if !errors.Is(err, fs.ErrExist) {
			break
		}
	}
	return file, err
}
