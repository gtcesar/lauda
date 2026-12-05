package lauda

import "github.com/gtcesar/lauda/internal/seal"

// Editor is a document that content can be added to. Both formats satisfy it,
// so the same code writes a .docx and an .odt.
type Editor interface {
	Document
	// Body is the main content. New blocks go at its end.
	Body() (Container, error)
	// SetBlock replaces each paragraph whose whole text is ${name} with what
	// build adds. A paragraph that also holds a picture, a note, a comment, a
	// bookmark or another thing that would be lost gives ErrUnsupported, and
	// nothing changes. The same if something build asks for cannot be done: the
	// error is returned.
	SetBlock(name string, build func(Container)) (int, error)
	// SetInline replaces every mark ${name} with what build adds to the line,
	// keeping the text around it. What is added starts with the formatting of the
	// mark, and the style given to each call adds to it or replaces it. build runs
	// once for each place, in reading order, and the paragraph it receives is
	// valid only while it runs; if it adds nothing, or is nil, the mark is only
	// removed. A place that cannot hold what was added, such as a link where the
	// mark is already inside one, gives ErrUnsupported, and nothing changes. The
	// same if something build asks for cannot be done: the error is returned.
	SetInline(name string, build func(Paragraph)) (int, error)
	// SetImage replaces every mark ${name} with an image.
	SetImage(name string, data []byte, style ...ImageStyle) (int, error)
	// RepeatRow repeats the table row that holds the mark ${mark}, once for
	// each of times, and calls fill with each copy. Rows joined by a vertical
	// merge are one group, repeated as a whole, whichever of them holds the
	// mark. Zero removes the row, and the table if no row is left. It returns
	// how many rows or groups of the template were repeated. If fill returns an
	// error the content stays as it was; the same happens, with ErrUnsupported,
	// for a group that joins header rows to others or whose rows are kept apart
	// in the file, and for content that cannot be copied, such as a note.
	RepeatRow(mark string, times int, fill func(i int, item Fragment) error) (int, error)
	// RepeatBlock repeats what is between a paragraph ${name} and a paragraph
	// ${/name}, and removes those two. Zero removes the content too, so it also
	// serves to show or hide a part of a template. fill may be nil. A paragraph
	// ${name} or ${/name} that also holds a bookmark, or anything else that
	// would be lost with it, gives ErrUnsupported, and nothing changes.
	RepeatBlock(name string, times int, fill func(i int, item Fragment) error) (int, error)
	// Section returns the last section.
	Section() (Section, error)
	// Sections lists the sections in reading order.
	Sections() ([]Section, error)
	// AddSection starts a new section on a new page.
	AddSection(style ...PageStyle) (Section, error)
	// Properties reads the title, author and other descriptions of the document.
	Properties() (Properties, error)
	// SetProperties writes the fields that are filled; an empty field keeps
	// what the document has. Keywords with no word count as empty.
	SetProperties(properties Properties) error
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
	SetInline(name string, build func(Paragraph)) (int, error)
	RepeatRow(mark string, times int, fill func(i int, item Fragment) error) (int, error)
	RepeatBlock(name string, times int, fill func(i int, item Fragment) error) (int, error)
}
