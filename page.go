package lauda

import "github.com/gtcesar/lauda/internal/seal"

// Pages. A document is made of one or more sections, and each section says the
// size of its pages and which header and footer they show.

// PaperSize is the size of a sheet, in portrait position.
type PaperSize struct {
	Width  Length
	Height Length
}

// Common paper sizes. Any other size can be written as a PaperSize.
var (
	A3     = PaperSize{Mm(297), Mm(420)}
	A4     = PaperSize{Mm(210), Mm(297)}
	A5     = PaperSize{Mm(148), Mm(210)}
	Letter = PaperSize{Inch(8.5), Inch(11)}
	Legal  = PaperSize{Inch(8.5), Inch(14)}
)

// Orientation is the position of the sheet.
type Orientation int

const (
	OrientationDefault Orientation = iota
	Portrait
	Landscape
)

// Margins are the four blank borders of a page or of a table cell. All four are
// applied together,
// so a zero here really means no margin.
type Margins struct {
	Top    Length
	Right  Length
	Bottom Length
	Left   Length
}

// PageStyle sets up the pages of a section. Zero fields are left as they are.
type PageStyle struct {
	Size        PaperSize
	Orientation Orientation
	Margins     *Margins // nil keeps the current margins

	HeaderDistance Length // from the top edge to the header
	FooterDistance Length // from the bottom edge to the footer

	FirstNumber int // restart the page numbering at this number
	// NumberFormat is how page numbers are written: 1, i, I, a or A.
	NumberFormat NumberFormat

	Columns   int    // columns of text, up to 45; 1 goes back to a single one
	ColumnGap Length // space between the columns; 1.27 cm when first set

	// Borders are the lines around the text of each page, at a small distance. A
	// side left at zero stays as it is.
	Borders Borders

	// VAlign places the text between the top and bottom margins. Only .docx has
	// it: in a .odt, VAlignMiddle and VAlignBottom give ErrUnsupported.
	VAlign VAlign
	// Continuous starts the section on the same page as the previous one. Only
	// .docx has it: a .odt gives ErrUnsupported.
	Continuous bool
}

// NumberFormat is the way a number is written.
type NumberFormat int

const (
	FormatDefault     NumberFormat = iota // stays as it is
	FormatDecimal                         // 1, 2, 3
	FormatLowerRoman                      // i, ii, iii
	FormatUpperRoman                      // I, II, III
	FormatLowerLetter                     // a, b, c
	FormatUpperLetter                     // A, B, C
)

// PageKind says which pages of a section show a header or a footer.
type PageKind int

const (
	DefaultPages PageKind = iota // every page without a more specific one
	FirstPage                    // only the first page of the section
	EvenPages                    // even pages; DefaultPages then means odd ones
)

// Section is a run of pages with the same setup.
type Section interface {
	Sealed(seal.Token) // only lauda implements this interface
	// SetPage changes the setup of the pages.
	SetPage(style PageStyle)
	// Header returns the header of the section, creating it if needed. New
	// content goes at its end. With no argument it is the one of DefaultPages.
	Header(kind ...PageKind) (Container, error)
	// Footer is the same for the bottom of the page.
	Footer(kind ...PageKind) (Container, error)
}
