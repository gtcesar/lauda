// Package odt opens and saves OpenDocument text files (.odt).
package odt

import (
	"fmt"
	"github.com/gtcesar/lauda/internal/config"
	"io"
	"strings"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/document"
	"github.com/gtcesar/lauda/internal/pack"
	"github.com/gtcesar/lauda/internal/xmltree"
)

// Document is an open .odt. It has every method of lauda.Editor, documented
// there, besides the ones declared in this package.
type Document struct {
	shared                // methods both formats have in common
	core   *document.Base // the same value, with what only this package uses

	mediaType string

	names     map[string]bool         // names already taken by styles and objects
	lastName  map[string]int          // last number given for each prefix of name
	images    map[string]int          // last number of a picture file, by extension
	styles    map[string]string       // automatic styles already written
	media     map[[32]byte]string     // images added so far, by their checksum
	pending   *xmltree.Node           // empty paragraph that starts a new section
	canonical map[*xmltree.Node]bool  // parts whose prefixes were made one
	distances map[string]lauda.Length // header distances asked before the header
	bookmarks map[string]bool         // names of the bookmarks; nil before looking
	tocNumber int                     // last number tried for the bookmark of a heading

	// The named styles as last listed, good while their element has this stamp.
	listed struct {
		from  *xmltree.Node
		stamp uint64
		list  []styleEntry
	}
}

// shared is an alias so that the embedded field is private.
type shared = document.Public

// This line makes the compiler check that Document satisfies lauda.Document.
var _ lauda.Editor = (*Document)(nil)

// ManifestEntry is one line of the manifest of the package.
type ManifestEntry = pack.ManifestEntry

const (
	textType     = "application/vnd.oasis.opendocument.text"
	templateType = "application/vnd.oasis.opendocument.text-template"
	contentPart  = "content.xml"
)

// Open reads an .odt from a path.
func Open(path string, options ...lauda.Option) (*Document, error) {
	settings := document.Configure(options)
	data, err := document.ReadFile(path, settings)
	if err != nil {
		return nil, err
	}
	return open(data, settings)
}

// OpenReader reads an .odt from any random access source.
func OpenReader(r io.ReaderAt, size int64, options ...lauda.Option) (*Document, error) {
	settings := document.Configure(options)
	data, err := document.ReadAt(r, size, settings)
	if err != nil {
		return nil, err
	}
	return open(data, settings)
}

// OpenBytes reads an .odt already in memory.
func OpenBytes(data []byte, options ...lauda.Option) (*Document, error) {
	return open(data, document.Configure(options))
}

func open(data []byte, settings config.Config) (*Document, error) {
	base, err := document.New(data, lauda.ODT, settings)
	if err != nil {
		return nil, err
	}
	// The manifest is mandatory; the "mimetype" file is only recommended.
	if !base.Package.Has(pack.ManifestName) {
		return nil, fmt.Errorf("%w: missing %s", lauda.ErrWrongFormat, pack.ManifestName)
	}
	entries, err := base.Package.Manifest()
	if err != nil {
		return nil, err
	}

	var mediaType string
	for _, e := range entries {
		if e.Encrypted {
			return nil, lauda.ErrEncrypted
		}
		// The entry "/" stands for the document as a whole.
		if e.Path == "/" {
			mediaType = e.MediaType
		}
	}
	if base.Package.Has("mimetype") {
		raw, err := base.Package.Read("mimetype")
		if err != nil {
			return nil, err
		}
		mediaType = strings.TrimSpace(string(raw))
	}
	if mediaType != textType && mediaType != templateType {
		return nil, fmt.Errorf("%w: type %q", lauda.ErrWrongFormat, mediaType)
	}
	if !base.Package.Has(contentPart) {
		return nil, fmt.Errorf("%w: missing %s", lauda.ErrWrongFormat, contentPart)
	}
	doc := &Document{shared: base, core: base, mediaType: mediaType}
	doc.core.Use(dialect{doc})
	return doc, nil
}

// MediaType is the declared type of the document (text or template).
func (d *Document) MediaType() string { return d.mediaType }

// Manifest lists the files declared by the package.
func (d *Document) Manifest() ([]ManifestEntry, error) {
	return d.core.Package.Manifest()
}
