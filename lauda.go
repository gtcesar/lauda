// Package lauda holds what .docx and .odt documents have in common: the
// interfaces, the options and the errors. To open a document use the package
// of its format, github.com/gtcesar/lauda/docx or .../odt.
//
// Documents can be opened, saved without losing content, read as text and
// filled from template marks written as ${name}, with rows and blocks repeated for
// the items of a list. Paragraphs, tables, images,
// styles, lists, headers, footers, links, notes, comments and tables of contents
// can be created through Editor. Tracked changes can be accepted or rejected.
package lauda

import (
	"errors"
	"github.com/gtcesar/lauda/internal/config"
	"github.com/gtcesar/lauda/internal/seal"
	"io"

	"github.com/gtcesar/lauda/internal/pack"
	"github.com/gtcesar/lauda/internal/xmltree"
)

// Format is the file format of a document.
type Format string

const (
	DOCX Format = "docx" // Office Open XML (Word)
	ODT  Format = "odt"  // OpenDocument Text (LibreOffice)
)

// Document is what every open document can do, whatever its format.
//
// This interface and the others of the library are implemented only by lauda,
// so that they can gain methods in later versions. A test that needs a double
// embeds the interface in a struct and defines the methods it uses.
type Document interface {
	Sealed(seal.Token) // only lauda implements this interface
	// Format tells which format the document is in.
	Format() Format
	// Parts lists the files inside the package, in their original order.
	Parts() []string
	// Text returns the text of the document, one paragraph per line, including
	// headers, footers and notes.
	Text() (string, error)
	// Variables lists the names of the template marks ${name}, without repeats.
	Variables() ([]string, error)
	// SetValue fills every mark ${name} and returns how many were filled.
	SetValue(name, value string) (int, error)
	// SetValues fills several marks in a single pass.
	SetValues(values map[string]string) (int, error)
	// Comments lists the comments of the document.
	Comments() ([]Comment, error)
	// RemoveComments deletes every comment and returns how many there were.
	RemoveComments() (int, error)
	// Changes lists the tracked changes still pending.
	Changes() ([]Change, error)
	// AcceptChanges makes every pending change final and returns how many
	// there were.
	AcceptChanges() (int, error)
	// RejectChanges undoes every pending change and returns how many there
	// were. Nothing is touched if one of them cannot be undone.
	RejectChanges() (int, error)
	// Err returns the first problem found by the methods that build content,
	// which return no error themselves. It is final: Save returns it too. What
	// can only be judged at the end, such as a table without cells, is not
	// here and shows only on Save.
	Err() error
	// Part returns a copy of the content of one of those files.
	Part(name string) ([]byte, error)
	// Save writes the document to any destination: file, HTTP response, buffer.
	Save(w io.Writer) error
	// SaveFile writes the document to a path.
	SaveFile(path string) error
}

// Limits protects the opening against files built to exhaust memory.
// A zero field means the default value.
type Limits = pack.Limits

// DefaultLimits returns the limits used when none is given.
func DefaultLimits() Limits { return pack.DefaultLimits() }

// Option changes how a document is opened. Options are made by this package,
// such as WithLimits.
type Option func(*config.Config)

// WithLimits replaces the safety limits.
func WithLimits(limits Limits) Option {
	return func(c *config.Config) { c.Limits = limits }
}

// WithDelimiters changes how the marks of a template are written, which is
// ${name} otherwise: WithDelimiters("{{", "}}") reads {{name}}, and the blocks of
// RepeatBlock end with {{/name}}. Neither may be empty or hold a line break or a
// tab: opening the document returns ErrInvalidReference.
func WithDelimiters(opening, closing string) Option {
	return func(c *config.Config) { c.Opening, c.Closing = opening, closing }
}

// Errors to be checked with errors.Is. The ones coming from the internal
// packages are repeated here so that users of the library can reach them.
var (
	// ErrWrongFormat: the package opens, but it is not the expected format.
	ErrWrongFormat = errors.New("lauda: document is not of the expected format")
	// ErrEncrypted: the content is protected by a password.
	ErrEncrypted = errors.New("lauda: document is password protected")

	// ErrUnsupported: the library does not do this yet for this document.
	ErrUnsupported = errors.New("lauda: not supported yet")

	ErrNotZip       = pack.ErrNotZip
	ErrTooLarge     = pack.ErrTooLarge
	ErrUnsafeName   = pack.ErrUnsafeName
	ErrPartNotFound = pack.ErrPartNotFound
	ErrMalformedXML = xmltree.ErrMalformed
	ErrDTD          = xmltree.ErrDTD
	ErrTooDeep      = xmltree.ErrTooDeep
)
