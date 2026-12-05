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
	// Place puts content where a mark started. node, before and after are what
	// ReplaceMarks gives.
	Place(part string, node *xmltree.Node, before, after string, content []*xmltree.Node) error
	// Discard drops what was kept elsewhere for a draft that is not used. It
	// is called while the draft is still in the tree.
	Discard(part string, draft *xmltree.Node) error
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
	name = markName(name)
	stories, err := b.stories(scope)
	if err != nil {
		return 0, err
	}
	var places []inlinePlace
	for _, s := range stories {
		for _, p := range s.paragraphs {
			pieces := b.dialect.Pieces(p.node)
			index := 0
			for _, m := range marks(pieces) {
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

	// In reading order, so that build can count the places.
	for _, p := range places {
		draft, err := format.Draft(p.part, p.start)
		if err != nil {
			return 0, err
		}
		drafts = append(drafts, draft)
		if build != nil {
			build(draft.Paragraph)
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
	for i := len(places) - 1; i >= 0; i-- {
		p := places[i]
		node, before, after, found := b.cutAt(p.paragraph, name, p.index)
		if !found {
			return count, fmt.Errorf("%w: mark %q is no longer there", lauda.ErrInvalidReference, name)
		}
		b.Changed(p.part)
		if err := format.Place(p.part, node, before, after, contents[i]); err != nil {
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
