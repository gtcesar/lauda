package lauda

import "github.com/gtcesar/lauda/internal/seal"

// Editor is a document that content can be added to. Both formats satisfy it,
// so the same code writes a .docx and an .odt.
type Editor interface {
	Document
	// Body is the main content. New blocks go at its end.
	Body() (Container, error)
	// SetBlock replaces each paragraph whose whole text is ${name} with what
	// build adds. A paragraph that also holds a picture, a note, a comment or
	// another thing that would be lost gives ErrUnsupported, and nothing changes.
	SetBlock(name string, build func(Container)) (int, error)
	// SetImage replaces every mark ${name} with an image.
	SetImage(name string, data []byte, style ...ImageStyle) (int, error)
	// RepeatRow repeats the table row that holds the mark ${mark}, once for
	// each of times, and calls fill with each copy. Zero removes the row, and
	// the table if no row is left. It returns how many rows of the template were
	// repeated. If fill returns an error the content stays as it was; the same
	// happens, with ErrUnsupported, for a row joined to others by a vertical
	// merge or holding something that cannot be copied, such as a note.
	RepeatRow(mark string, times int, fill func(i int, item Fragment) error) (int, error)
	// RepeatBlock repeats what is between a paragraph ${name} and a paragraph
	// ${/name}, and removes those two. Zero removes the content too, so it also
	// serves to show or hide a part of a template. fill may be nil.
	RepeatBlock(name string, times int, fill func(i int, item Fragment) error) (int, error)
	// Section returns the last section.
	Section() (Section, error)
	// Sections lists the sections in reading order.
	Sections() ([]Section, error)
	// AddSection starts a new section on a new page.
	AddSection(style ...PageStyle) (Section, error)
	// DefineStyle stores a named style in the document.
	DefineStyle(style NamedStyle) error
	// Styles lists the styles of the document.
	Styles() ([]StyleInfo, error)
	// SetDefaultText sets the base formatting of the document.
	SetDefaultText(style TextStyle) error
}

// Fragment is one copy made by RepeatRow or RepeatBlock. Its methods are those
// of the document, limited to that copy, and work only while fill runs.
type Fragment interface {
	Sealed(seal.Token) // only lauda implements this interface
	SetValue(name, value string) (int, error)
	SetValues(values map[string]string) (int, error)
	SetImage(name string, data []byte, style ...ImageStyle) (int, error)
	SetBlock(name string, build func(Container)) (int, error)
	RepeatRow(mark string, times int, fill func(i int, item Fragment) error) (int, error)
	RepeatBlock(name string, times int, fill func(i int, item Fragment) error) (int, error)
}
