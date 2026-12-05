package lauda

// Reviewing: the comments people leave on a document and the changes recorded
// while editing it.

import "time"

// Comment is a note left by a reviewer beside the text.
type Comment struct {
	Author string
	Date   time.Time // zero when the document does not say
	Text   string
}

// ChangeKind says what a tracked change did.
type ChangeKind int

const (
	Insertion  ChangeKind = iota + 1 // content added
	Deletion                         // content removed
	Formatting                       // only the look changed
)

// Change is one tracked change, not yet accepted or rejected. Editing
// programs often record what looks like a single edit as several of them.
type Change struct {
	Kind   ChangeKind
	Author string
	Date   time.Time // zero when the document does not say
	Text   string    // inserted or deleted text, when there is any
}
