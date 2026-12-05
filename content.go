package lauda

// This file is the contract for creating content. It is the same idea in every
// format: a Container receives paragraphs, images and tables, whether it is the
// body of the document or a table cell.

import (
	"errors"
	"github.com/gtcesar/lauda/internal/seal"
	"math"
)

// ErrInvalidStyle: a style has a value that cannot be written, such as a colour
// that is not RRGGBB.
var ErrInvalidStyle = errors.New("lauda: invalid style")

// ErrInvalidImage: the data is not a PNG, JPEG or GIF image.
var ErrInvalidImage = errors.New("lauda: invalid image or unsupported format")

// Length is a measure. Build it with Cm, Mm, Inch, Pt or Px and the library
// converts it to whatever unit the format asks for.
type Length int64

// One unit of each, counted in EMU, the finest unit of Office Open XML.
const (
	emuPerInch = 914_400
	emuPerCm   = 360_000
	emuPerPt   = 12_700
	emuPerPx   = 9_525 // a screen pixel, 1/96 of an inch
)

// Cm is a length in centimetres.
func Cm(v float64) Length { return Length(math.Round(v * emuPerCm)) }

// Mm is a length in millimetres.
func Mm(v float64) Length { return Cm(v / 10) }

// Inch is a length in inches.
func Inch(v float64) Length { return Length(math.Round(v * emuPerInch)) }

// Pt is a length in points, 1/72 of an inch.
func Pt(v float64) Length { return Length(math.Round(v * emuPerPt)) }

// Px is a length in screen pixels, 1/96 of an inch.
func Px(v float64) Length { return Length(math.Round(v * emuPerPx)) }

// Align is the horizontal alignment of a paragraph or of a table.
type Align int

const (
	AlignDefault Align = iota
	AlignLeft
	AlignCenter
	AlignRight
	AlignJustify // paragraphs only
)

// VAlign is the vertical alignment inside a table cell.
type VAlign int

const (
	VAlignDefault VAlign = iota
	VAlignTop
	VAlignMiddle
	VAlignBottom
)

// The zero value of every style field means "leave as the document says", so a
// style only needs the fields that matter.

// TextPosition raises or lowers text in relation to the line.
type TextPosition int

const (
	PositionDefault TextPosition = iota
	Superscript                  // raised and smaller, as in m²
	Subscript                    // lowered and smaller, as in H₂O
)

// TextStyle formats a run of text.
type TextStyle struct {
	Style     string // name of a character style of the document
	Font      string
	Size      float64 // in points
	Color     string  // RRGGBB, with or without "#"
	Bold      bool
	Italic    bool
	Underline bool
	Strike    bool
	// Background is the colour behind the text, RRGGBB.
	Background string
	Position   TextPosition
	// Caps shows every letter as a capital; SmallCaps shows the small letters
	// as smaller capitals. The text itself does not change. Only one of them.
	Caps      bool
	SmallCaps bool
	// UnderlineStyle draws another kind of line and underlines by itself,
	// without Underline.
	UnderlineStyle UnderlineStyle
	DoubleStrike   bool // instead of Strike
	// LetterSpacing opens the space between letters; a negative value closes it.
	LetterSpacing Length
	Hidden        bool // not shown nor printed; Text still reads it
	// Language of text in Latin script, such as "pt-BR" or "en", which editors
	// use to check spelling and to break words.
	Language string
}

// UnderlineStyle is the kind of line under text.
type UnderlineStyle int

const (
	UnderlineDefault UnderlineStyle = iota // as Underline says
	UnderlineSingle
	UnderlineDouble
	UnderlineThick
	UnderlineDotted
	UnderlineDashed
	UnderlineWavy
	UnderlineWords // under the words, not the spaces
)

// TabAlign says how text sits at a tab stop.
type TabAlign int

const (
	TabLeft    TabAlign = iota // the text starts at the stop
	TabCenter                  // the text is centred on it
	TabRight                   // the text ends at it
	TabDecimal                 // the decimal separator sits on it, to line up numbers
)

// TabLeader fills the space before a tab stop.
type TabLeader int

const (
	LeaderNone TabLeader = iota
	LeaderDots
	LeaderDashes
	LeaderLine
)

// Tab is a tab stop: where the text after a "\t" goes.
type Tab struct {
	Position Length // from the left margin of the page
	Align    TabAlign
	Leader   TabLeader
	// Separator is what TabDecimal lines up in a .odt, "." if zero. A .docx
	// follows the language of the editor.
	Separator rune
}

// Border is a line on one side of a paragraph or of a table cell. Giving only the Width or only
// the Color is enough: the line is then black, or half a point wide.
type Border struct {
	Width Length // from Pt(0.25) to Pt(12)
	Color string // RRGGBB
	None  bool   // no line, even if a named style draws one
}

// Borders are the lines around something, side by side. A side left at zero
// stays as the document says.
type Borders struct {
	Top, Bottom, Left, Right Border
}

// AllBorders is the same line on the four sides.
func AllBorders(b Border) Borders { return Borders{Top: b, Bottom: b, Left: b, Right: b} }

// ParagraphStyle formats a whole paragraph.
type ParagraphStyle struct {
	Style       string // name of a paragraph style of the document
	Align       Align
	SpaceBefore Length
	SpaceAfter  Length
	// NoSpaceBefore and NoSpaceAfter leave no space, even if a named style or
	// the document gives some: a SpaceBefore or SpaceAfter of zero inherits it.
	// Each one cannot go with the length of the same side.
	NoSpaceBefore bool
	NoSpaceAfter  bool
	IndentLeft    Length
	IndentRight   Length
	// IndentFirstLine moves the first line in relation to the others. A
	// negative value leaves it to the left of them (a hanging indent).
	IndentFirstLine Length
	LineSpacing     float64 // in lines: 1 is single, 1.5, 2 is double
	Tabs            []Tab
	Borders         Borders
	Background      string // colour behind the paragraph, RRGGBB
	KeepNext        bool   // stay on the same page as the next paragraph
	PageBreakBefore bool
	KeepLines       bool // do not split the paragraph between pages
	// WidowControl keeps at least two lines together at the top and at the
	// bottom of a page.
	WidowControl bool
	// ContextualSpacing leaves out the space between paragraphs of the same
	// style, as in a list.
	ContextualSpacing bool
}

// TableStyle formats a table.
type TableStyle struct {
	Width   Length
	Align   Align
	Borders bool // single lines around the table and its cells
	// FixedLayout keeps the widths of the columns whatever is typed in them.
	// The columns of a .odt are always like this.
	FixedLayout bool
	// Style is the name of a table style the document has. Only .docx has them:
	// a .odt gives ErrUnsupported.
	Style string
}

// RowStyle formats a table row.
type RowStyle struct {
	Height Length // minimum height
	// ExactHeight keeps the row at Height, hiding what does not fit.
	ExactHeight bool
	Header      bool // repeat at the top of every page; only for the first rows
	NoSplit     bool // do not break the row between pages
}

// CellStyle formats a table cell and says how many columns and rows it covers.
type CellStyle struct {
	ColSpan    int
	RowSpan    int
	VAlign     VAlign
	Background string // RRGGBB
	// Borders are the lines of this cell. A side left at zero follows the table.
	// The line between two cells belongs to both: to take it away, say None on
	// both sides of it.
	Borders Borders
	// Margins is the space between the lines of the cell and what is in it. All
	// four apply together; nil keeps the usual ones.
	Margins *Margins
	// Direction turns the text of the cell on its side.
	Direction TextDirection
}

// TextDirection is the way the lines of a cell run.
type TextDirection int

const (
	TextHorizontal  TextDirection = iota
	TextBottomToTop               // turned to the left, read from the bottom up
	TextTopToBottom               // turned to the right, read from the top down
)

// ImageStyle sets the size of an image.
//
// With no size the image keeps its pixel size at 96 dpi, reduced if it is wider
// than the text of the page. With only Width or only Height, the other follows
// the proportion. With both, the image is fitted inside that box without being
// distorted, unless Stretch is set.
type ImageStyle struct {
	Width   Length
	Height  Length
	Stretch bool // use exactly Width and Height, even if it distorts

	// Wrap lets the image float, out of the line of text. The fields below are
	// only for such an image: with WrapInline they give ErrInvalidStyle.
	Wrap ImageWrap
	// X and Y are measured from the left of the column and the top of the
	// paragraph that holds the image or, with FromPage, from the corner of the
	// sheet. Negative values go left and up.
	X, Y     Length
	FromPage bool
	Align    Align  // left, center or right, instead of X
	VAlign   VAlign // top, middle or bottom of the sheet, instead of Y; needs FromPage
}

// ImageWrap says how text goes around an image.
type ImageWrap int

const (
	WrapInline    ImageWrap = iota // in the line, like a large character
	WrapSquare                     // floating, text on both sides
	WrapTopBottom                  // floating, text only above and below
	WrapBehind                     // behind the text, as a watermark
	WrapFront                      // over the text, as a stamp
)

// Block is what a Container holds: a Paragraph or a Table. Use a type switch
// to tell them apart.
type Block interface {
	Sealed(seal.Token) // only lauda implements this interface
	// Remove takes the block out of the document. It returns ErrUnsupported,
	// changing nothing, if the block holds something that would be lost with
	// it: a picture, a note, a comment, a tracked change, a page break typed in
	// the text, the end of a section or half of a field or bookmark.
	Remove() error
	// Before returns a Container that writes right before the block, in the
	// same section. It lists nothing with Blocks.
	Before() (Container, error)
	// After is like Before, right after the block. What is added one call after
	// the other keeps that order.
	After() (Container, error)
}

// Container is anything that holds blocks: the body or a table cell. Each
// method takes the style as an optional last argument.
type Container interface {
	Sealed(seal.Token) // only lauda implements this interface
	// AddParagraph appends an empty paragraph.
	AddParagraph(style ...ParagraphStyle) Paragraph
	// AddText appends a paragraph with one run of text.
	AddText(text string, style ...TextStyle) Paragraph
	// AddImage appends a paragraph with a PNG, JPEG or GIF image.
	AddImage(data []byte, style ...ImageStyle) Paragraph
	// AddHeading appends a title of level 1 to 9, using the heading style of
	// the document or creating it.
	AddHeading(level int, text string) Paragraph
	// AddList starts a bulleted or numbered list at this place.
	AddList(style ...ListStyle) List
	// AddTable appends a table.
	AddTable(style ...TableStyle) Table
	// AddTOC appends a table of contents. The entries are the headings of the
	// body, collected when the document is saved, so they may be added later.
	AddTOC(style ...TOCStyle)
	// Blocks lists the paragraphs and tables the container holds, in reading
	// order. Content controls, sections and lists are looked into, so an item
	// of a list shows as a paragraph. Deleted text of tracked changes and the
	// generated entries of a table of contents are left out. The container
	// given by SetBlock lists nothing.
	Blocks() []Block
}

// Paragraph receives runs of text, each with its own formatting.
type Paragraph interface {
	Block
	// AddText appends a run. It returns the paragraph, so calls can be chained.
	AddText(text string, style ...TextStyle) Paragraph
	// AddImage appends an image in the line, like a large character.
	AddImage(data []byte, style ...ImageStyle) Paragraph
	// AddPageNumber appends the number of the page, kept up to date by the
	// editor. It is usually put in a header or footer.
	AddPageNumber(style ...TextStyle) Paragraph
	// AddPageCount appends the total number of pages.
	AddPageCount(style ...TextStyle) Paragraph
	// AddLink appends text that opens target when clicked: a web or e-mail
	// address, or "#name" to go to a bookmark of the document.
	AddLink(target, text string, style ...TextStyle) Paragraph
	// AddBookmark names this place so links can point to it. The name starts
	// with a letter and has letters, digits and "_", up to 40 characters.
	AddBookmark(name string) Paragraph
	// AddFootnote puts a note number here and returns the paragraph of the
	// note, at the foot of the page, where its text is added. Notes are only
	// accepted in the body.
	AddFootnote() Paragraph
	// AddEndnote is like AddFootnote, with the note at the end of the document.
	AddEndnote() Paragraph
	// AddComment comments on what the paragraph holds so far and returns the
	// paragraph of the comment, where its text is added. Comments are only
	// accepted in the body.
	AddComment(author string) Paragraph
	// Text returns what the paragraph reads as. It is empty for a paragraph that
	// would expand past the limit Document.Text reports with ErrTooLarge.
	Text() string
	// Style returns the name of the paragraph style, or "" for the default one.
	// The built in headings are "Heading 1" to "Heading 9" in both formats.
	Style() string
	// HeadingLevel returns 1 to 9 for a heading and 0 for anything else.
	HeadingLevel() int
	// Replace changes every occurrence of old, keeping the formatting of the
	// place where each one starts, and returns how many were changed. A match
	// cannot cross a line break, a tab or a field.
	Replace(old, new string) (int, error)
	// SetText puts text in the place of everything the paragraph holds. The
	// new text takes the formatting of the old one, with style added. Links and
	// fields go with the old text; what Remove would refuse is refused too,
	// except the end of a section, and content controls are refused as well.
	SetText(text string, style ...TextStyle) error
	// SetStyle changes the formatting of the paragraph. Fields left at their
	// zero value keep what the paragraph has.
	SetStyle(style ParagraphStyle) error
}

// Table is built row by row.
type Table interface {
	Block
	// AddRow appends a row. In a table being built the row comes empty, to
	// take cells with AddCell. In a table obtained from Blocks the row comes
	// with the cells of the last one, empty and formatted like them: fill them
	// through Cells.
	AddRow(style ...RowStyle) Row
	// Rows lists the rows of the table, header rows included. A .odt may write
	// rows that are alike only once: one Row then stands for all of them, and
	// the same goes for Cells.
	Rows() []Row
}

// Row is built cell by cell. Columns taken by a RowSpan from above are filled
// automatically; add only the cells that are really there.
type Row interface {
	Sealed(seal.Token) // only lauda implements this interface
	// AddCell works on a row being built. A row of a table obtained from
	// Blocks does not take new cells: Save returns ErrUnsupported.
	AddCell(width Length, style ...CellStyle) Cell
	// Cells lists the cells of the row. A place covered by a cell merged from
	// the left or from above is not listed. The first text added to an empty
	// cell goes into its empty paragraph, keeping the formatting of it.
	Cells() []Cell
	// Remove takes the row out of the table, and the table with its last row.
	// A merged cell that starts in the row moves down with its content. It
	// returns ErrUnsupported, changing nothing, for what Block.Remove refuses,
	// and when the cell that moves down would cover content of the row below.
	// Of a Row that stands for several, one of them is removed.
	Remove() error
}

// Cell holds blocks, like the body.
type Cell interface {
	Container
}
