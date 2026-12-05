package lauda

// Links, bookmarks, notes and the table of contents: content that refers to
// another place, inside or outside the document.

import "errors"

// ErrInvalidReference: a link target or a bookmark name cannot be written.
var ErrInvalidReference = errors.New("lauda: invalid link or bookmark")

// TOCStyle sets up a table of contents.
type TOCStyle struct {
	Title    string // heading above the entries; empty means none
	MinLevel int    // first heading level listed; zero means 1
	MaxLevel int    // last heading level listed; zero means 3
}
