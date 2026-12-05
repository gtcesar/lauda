package lauda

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
