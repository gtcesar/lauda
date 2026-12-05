package document

// Changing what a document already has: telling whether a reference still
// points into it, the places beside a block and replacing text.

import (
	"fmt"
	"strings"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/xmltree"
)

// Anchor is a place beside a block of the document.
type Anchor struct {
	Node  *xmltree.Node
	After bool
}

// Insert puts a node at the place. Nodes inserted one after the other keep the
// order in which they came.
func (a *Anchor) Insert(node *xmltree.Node) {
	if !a.After {
		a.Node.InsertBefore(node)
		return
	}
	a.Node.InsertAfter(node)
	a.Node = node
}

// Removed records content the caller took out of the document.
func (b *Base) Removed(node *xmltree.Node) {
	if b.removed == nil {
		b.removed = map[*xmltree.Node]bool{}
	}
	b.removed[node] = true
}

// Stale reports a node that is, or is inside, content that was removed.
func (b *Base) Stale(node *xmltree.Node) bool {
	for ; node != nil; node = node.Parent() {
		if b.removed[node] {
			return true
		}
	}
	return false
}

// Writing is called before adding to a node. Adding to removed content would be
// lost without a word, so Save reports it.
func (b *Base) Writing(node *xmltree.Node) {
	if b.Stale(node) {
		b.Fail(fmt.Errorf("%w: content added to something that was removed", lauda.ErrInvalidReference))
	}
}

// Attached refuses a node that is no longer in its part.
func (b *Base) Attached(part string, node *xmltree.Node) error {
	tree, err := b.Tree(part)
	if err != nil {
		return err
	}
	for root := tree.Root(); node != nil; node = node.Parent() {
		if node == root {
			return nil
		}
	}
	return fmt.Errorf("%w: that content was removed from the document", lauda.ErrInvalidReference)
}

// Replace does the work of lauda.Paragraph.Replace.
func (b *Base) Replace(part string, paragraph *xmltree.Node, old, new string) (int, error) {
	if old == "" {
		return 0, fmt.Errorf("%w: nothing to look for", lauda.ErrInvalidReference)
	}
	if err := b.dialect.Check(paragraph); err != nil {
		return 0, err
	}
	pieces := b.dialect.Pieces(paragraph)
	text := join(pieces)
	var edits []edit
	count := 0
	for at := 0; ; {
		found := strings.Index(text[at:], old)
		if found < 0 {
			break
		}
		begin := at + found
		// As with marks, a match cannot cross a break, a tab or a field.
		if crossesSeparator(pieces, begin, begin+len(old)) {
			at = begin + 1
			continue
		}
		at = begin + len(old)
		edits = append(edits, edit{begin: begin, end: at, value: new})
		if !duplicateAt(pieces, begin) {
			count++
		}
	}
	if len(edits) > 0 {
		b.apply(pieces, edits)
		b.Changed(part)
	}
	return count, nil
}
