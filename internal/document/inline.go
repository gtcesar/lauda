package document

// Putting formatted content in the place of a mark, in the middle of a line.
// What build adds goes first into a draft kept beside each mark; the marks are
// replaced only when every draft was accepted, so it is all or nothing.

import (
	"fmt"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/xmltree"
)

// Draft is where the content of one place is built.
type Draft struct {
	Node      *xmltree.Node   // provisional element holding what was added
	Paragraph lauda.Paragraph // adds to Node
	Refused   func() string   // what was added that the place cannot hold, or ""
}

// Inliner is what each format knows about content in the middle of a line.
type Inliner interface {
	// Draft puts a provisional element beside the text node where a mark starts.
	Draft(part string, node *xmltree.Node) (Draft, error)
	// Place puts content where a mark started. node, before, after and write are
	// what ReplaceMarks gives.
	Place(part string, node *xmltree.Node, before, after string, write Writer, content []*xmltree.Node) error
	// Discard drops what was kept elsewhere for a draft that is not used. It
	// is called while the draft is still in the tree.
	Discard(part string, draft *xmltree.Node) error
	// Copy fits content built once to be written a second time, for older
	// programs: what must exist only once leaves it.
	Copy(part string, nodes []*xmltree.Node) error
}

// Twins tells, for each paragraph that is content repeated for older programs,
// which earlier one it repeats; -1 for the others. The two are in the same
// place of the two versions.
func (b *Base) Twins(paragraphs []*xmltree.Node) []int {
	within := func(node, of *xmltree.Node) bool {
		for ; node != nil; node = node.Parent() {
			if node == of {
				return true
			}
		}
		return false
	}
	twins := make([]int, len(paragraphs))
	for i, paragraph := range paragraphs {
		twins[i] = -1
		older := paragraph
		for older != nil && !(older.Kind() == xmltree.ElementKind && b.dialect.Duplicate(older)) {
			older = older.Parent()
		}
		if older == nil || older.Parent() == nil {
			continue
		}
		nth := 0
		for _, other := range paragraphs[:i] {
			if within(other, older) {
				nth++
			}
		}
		for j, other := range paragraphs[:i] {
			if within(other, older.Parent()) && !within(other, older) {
				if nth == 0 {
					twins[i] = j
					break
				}
				nth--
			}
		}
	}
	return twins
}

// inlinePlace is one mark to replace.
type inlinePlace struct {
	part      string
	paragraph *xmltree.Node
	start     *xmltree.Node // text node where the mark starts
	index     int           // which of the marks of this name in the paragraph
	duplicate bool
}

// SetInline does the work of lauda.Editor.SetInline.
func (b *Base) SetInline(format Inliner, scope *Scope, name string, build func(lauda.Paragraph)) (count int, err error) {
	name = b.markName(name)
	stories, err := b.stories(scope)
	if err != nil {
		return 0, err
	}
	var places []inlinePlace
	for _, s := range stories {
		for _, p := range s.paragraphs {
			pieces := b.dialect.Pieces(p.node)
			index := 0
			for _, m := range b.marks(pieces) {
				if m.name != name {
					continue
				}
				places = append(places, inlinePlace{part: s.name, paragraph: p.node, index: index,
					start: pieceAt(pieces, m.begin).Node, duplicate: p.duplicate || m.duplicate})
				index++
			}
		}
	}

	var drafts []Draft
	done := false
	// A defer also runs if build panics: no draft stays in the tree.
	defer func() {
		if done {
			return
		}
		for i, draft := range drafts {
			if discardErr := format.Discard(places[i].part, draft.Node); err == nil {
				err = discardErr
			}
			draft.Node.Remove()
		}
	}()

	paragraphs := make([]*xmltree.Node, len(places))
	for i, p := range places {
		paragraphs[i] = p.paragraph
	}
	twins := b.Twins(paragraphs)

	// In reading order, so that build can count the places.
	for i, p := range places {
		draft, err := format.Draft(p.part, p.start)
		if err != nil {
			return 0, err
		}
		drafts = append(drafts, draft)
		if j := twins[i]; j >= 0 {
			for _, child := range drafts[j].Node.Children() {
				draft.Node.Append(child.Clone())
			}
			if err := format.Copy(p.part, draft.Node.Children()); err != nil {
				return 0, err
			}
			continue
		}
		if build != nil {
			if err := b.Trial(func() { build(draft.Paragraph) }); err != nil {
				return 0, err
			}
		}
		if what := draft.Refused(); what != "" {
			return 0, fmt.Errorf("%w: mark %q is where %s cannot go", lauda.ErrUnsupported, name, what)
		}
	}
	done = true

	// Every draft leaves the tree before the first paragraph is read again.
	contents := make([][]*xmltree.Node, len(drafts))
	for i, draft := range drafts {
		contents[i] = take(draft)
	}
	// From the last to the first: what is inserted never comes before a mark
	// still to be replaced, even if it looks like one.
	var c *cutter
	var cutting *xmltree.Node
	for i := len(places) - 1; i >= 0; i-- {
		p := places[i]
		if p.paragraph != cutting {
			c, cutting = b.cutter(p.paragraph, name), p.paragraph
		}
		if c.left() != p.index+1 {
			return count, fmt.Errorf("%w: mark %q is no longer there", lauda.ErrInvalidReference, name)
		}
		node, before, after, write, _ := c.last()
		b.Changed(p.part)
		if err := format.Place(p.part, node, before, after, write, contents[i]); err != nil {
			return count, err
		}
		if !p.duplicate {
			count++
		}
	}
	return count, nil
}

// take removes a draft from the tree and returns what it holds.
func take(draft Draft) []*xmltree.Node {
	content := append([]*xmltree.Node(nil), draft.Node.Children()...)
	for _, node := range content {
		node.Remove()
	}
	draft.Node.Remove()
	return content
}

// pieceAt is the piece that holds a position of the joined text.
func pieceAt(pieces []Piece, position int) Piece {
	end := 0
	for _, piece := range pieces {
		if end += len(piece.Text); position < end {
			return piece
		}
	}
	return Piece{}
}
