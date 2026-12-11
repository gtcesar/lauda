package lauda

// Named styles and lists. A named style keeps formatting in one place: change
// the style and every paragraph that uses it changes with it.

import (
	"errors"
	"github.com/gtcesar/lauda/internal/seal"
)

// ErrUnknownStyle: the document has no style with that name.
var ErrUnknownStyle = errors.New("lauda: style not found in the document")

// NamedStyle describes a style to be stored in the document.
type NamedStyle struct {
	Name    string
	BasedOn string // style it inherits from; empty means the default one
	Next    string // style of the paragraph that follows, when typing

	// Character makes a style for runs of text; otherwise it is for paragraphs.
	Character bool

	Paragraph ParagraphStyle // ignored by character styles
	Text      TextStyle

	// Level from 1 to 9 makes the style a heading, which the editor lists in
	// its navigation and in the table of contents.
	Level int
}

// StyleInfo identifies a style that the document already has.
type StyleInfo struct {
	ID        string
	Name      string
	Character bool
}

// ListKind says what comes before each item.
type ListKind int

const (
	Bullets ListKind = iota
	Numbers
)

// ListStyle sets up a list.
type ListStyle struct {
	Kind  ListKind
	Start int // first number; zero means 1
	// Levels changes how each depth looks, from the outermost, up to 9. A depth
	// that is not here, or is left at zero, follows Kind.
	Levels []ListLevel
}

// ListLevel is what comes before the items of one depth of a list: a symbol,
// given by Bullet, or a number, given by any of Format, Pattern, Parents and
// Start.
type ListLevel struct {
	Bullet string // one character
	Format NumberFormat
	// Pattern is the text around the number, "%" standing for it: "%)" or
	// "Art. %". It is "%." if empty.
	Pattern string
	Parents bool // the numbers of the outer levels come first, as in 1.2.3
	Start   int  // first number; zero means 1
	// Indent is where the text of the items starts, from the margin; zero keeps
	// 1.27 cm for each depth.
	Indent Length
	// Hanging is the room the symbol or the number has to the left of the text;
	// zero keeps 0.635 cm. A long Pattern, such as "Chapter %", needs more: a
	// number that does not fit pushes the text of its item further right than
	// Indent. It cannot be more than the indent.
	Hanging Length
}

// List receives items. Each list counts on its own.
type List interface {
	Sealed(seal.Token) // only lauda implements this interface
	// AddItem appends an empty item. The level goes from 0, the outermost, to 8.
	AddItem(level ...int) Paragraph
}
