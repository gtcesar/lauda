// Package docx opens and saves Word documents (.docx).
package docx

import (
	"fmt"
	"github.com/gtcesar/lauda/internal/config"
	"io"
	"slices"
	"strings"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/document"
	"github.com/gtcesar/lauda/internal/pack"
	"github.com/gtcesar/lauda/internal/xmltree"
)

// Document is an open .docx. It has every method of lauda.Editor, documented
// there, besides the ones declared in this package.
type Document struct {
	shared                // methods both formats have in common
	core   *document.Base // the same value, with what only this package uses

	mainPart string

	media     map[[32]byte]string    // images added so far, by their checksum
	images    map[string]int         // last number of a picture file, by extension
	drawingID int                    // last id used by a drawing; 0 before looking
	canonical map[*xmltree.Node]bool // parts whose prefixes were made one

	bookmarks  map[string]bool // names of the bookmarks; nil before looking
	bookmarkID int             // last id used by a bookmark
	tocNumber  int             // last number tried for the bookmark of a heading

	// The styles as last listed, good while their element and each of them
	// have the stamps they had.
	listed struct {
		from       *xmltree.Node
		stamp      uint64
		list       []styleEntry
		paragraphs map[string]styleEntry
	}
}

// shared is an alias so that the embedded field is private.
type shared = document.Public

// This line makes the compiler check that Document satisfies lauda.Document.
var _ lauda.Document = (*Document)(nil)

// Relationship is a link from a part to another part or to an external address.
type Relationship = pack.Relationship

// The relationship that points to the main document, in the transitional and
// in the strict variants of the standard.
var officeDocumentTypes = map[string]bool{
	"http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument": true,
	"http://purl.oclc.org/ooxml/officeDocument/relationships/officeDocument":             true,
}

// Content types of a text document or template, with or without macros.
var mainContentTypes = map[string]bool{
	"application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml": true,
	"application/vnd.openxmlformats-officedocument.wordprocessingml.template.main+xml": true,
	"application/vnd.ms-word.document.macroEnabled.main+xml":                           true,
	"application/vnd.ms-word.template.macroEnabledTemplate.main+xml":                   true,
}

// Open reads a .docx from a path.
func Open(path string, options ...lauda.Option) (*Document, error) {
	settings := document.Configure(options)
	data, err := document.ReadFile(path, settings)
	if err != nil {
		return nil, err
	}
	return open(data, settings)
}

// OpenReader reads a .docx from any random access source.
func OpenReader(r io.ReaderAt, size int64, options ...lauda.Option) (*Document, error) {
	settings := document.Configure(options)
	data, err := document.ReadAt(r, size, settings)
	if err != nil {
		return nil, err
	}
	return open(data, settings)
}

// OpenBytes reads a .docx already in memory.
func OpenBytes(data []byte, options ...lauda.Option) (*Document, error) {
	return open(data, document.Configure(options))
}

// open finds the main part the way the standard says: through the package
// relationships, never by assuming it is word/document.xml.
func open(data []byte, settings config.Config) (*Document, error) {
	base, err := document.New(data, lauda.DOCX, settings)
	if err != nil {
		return nil, err
	}
	base.Package.FoldNames()
	if !base.Package.Has(pack.ContentTypesName) {
		return nil, fmt.Errorf("%w: missing %s", lauda.ErrWrongFormat, pack.ContentTypesName)
	}
	rels, err := base.Package.Relationships("")
	if err != nil {
		return nil, err
	}
	var mainPart string
	for _, r := range rels {
		if officeDocumentTypes[r.Type] {
			mainPart = pack.ResolveTarget("", r)
			break
		}
	}
	if mainPart == "" || !base.Package.Has(mainPart) {
		return nil, fmt.Errorf("%w: no main document", lauda.ErrWrongFormat)
	}
	// A spreadsheet or a presentation has the same layout; the type tells them apart.
	contentType, err := base.Package.ContentType(mainPart)
	if err != nil {
		return nil, err
	}
	if !mainContentTypes[strings.TrimSpace(contentType)] {
		return nil, fmt.Errorf("%w: main document of type %q", lauda.ErrWrongFormat, contentType)
	}
	doc := &Document{shared: base, core: base, mainPart: base.Package.Name(mainPart)}
	doc.core.Use(dialect{doc})
	return doc, nil
}

// MainPart is the name of the part holding the body of the document.
func (d *Document) MainPart() string { return d.mainPart }

// ContentType returns the declared type of a part.
func (d *Document) ContentType(part string) (string, error) {
	return d.core.Package.ContentType(part)
}

// Relationships lists the links of a part. An empty name gives the links of
// the package itself.
func (d *Document) Relationships(part string) ([]Relationship, error) {
	rels, err := d.core.Package.Relationships(part)
	return slices.Clone(rels), err
}

// resolve turns the target of a relationship into a part name.
func resolve(source string, r Relationship) string { return pack.ResolveTarget(source, r) }

var _ lauda.Editor = (*Document)(nil)
