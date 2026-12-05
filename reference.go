package lauda

// Links, bookmarks, notes and the table of contents: content that refers to
// another place, inside or outside the document.

import "errors"

// ErrInvalidReference: a link target, a bookmark name or a template mark cannot
// be used as given.
var ErrInvalidReference = errors.New("lauda: invalid link, bookmark or mark")

// TOCStyle sets up a table of contents.
type TOCStyle struct {
	Title    string // heading above the entries; empty means none
	MinLevel int    // first heading level listed; zero means 1
	MaxLevel int    // last heading level listed; zero means 3
}
