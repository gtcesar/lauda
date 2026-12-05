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
}

// List receives items. Each list counts on its own.
type List interface {
	Sealed(seal.Token) // only lauda implements this interface
	// AddItem appends an empty item. The level goes from 0, the outermost, to 8.
	AddItem(level ...int) Paragraph
}
