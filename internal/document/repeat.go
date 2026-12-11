package document

// Repeating a table row or a block of a template. The copies go into the tree
// right before the original, between two XML comments that mark where each one
// starts and ends, so that filling a copy reaches nothing else. The original is
// removed only when every copy was filled without error.

import (
	"fmt"
	"slices"
	"strings"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/seal"
	"github.com/gtcesar/lauda/internal/xmltree"
)

// Scope is a stretch of siblings of one part: what is between two markers. A
// nil Scope means the whole document.
type Scope struct {
	Part       string
	begin, end *xmltree.Node
	closed     bool // the markers are gone
}

// nodes lists what is between the two markers now. It is read each time,
// because filling may add and remove nodes.
func (s *Scope) nodes() []*xmltree.Node {
	parent := s.begin.Parent()
	if parent == nil {
		return nil
	}
	if s.end.Parent() != parent {
		return nil
	}
	return parent.ChildrenBetween(s.begin.Index()+1, s.end.Index())
}

// holds reports whether the node is one of the scope or inside one.
func (s *Scope) holds(node *xmltree.Node) bool {
	if s == nil {
		return true
	}
	nodes := s.nodes()
	for ; node != nil; node = node.Parent() {
		if slices.Contains(nodes, node) {
			return true
		}
	}
	return false
}

// scoped reads the paragraphs of a scope.
func (b *Base) scoped(scope *Scope) (story, error) {
	tree, err := b.Tree(scope.Part)
	if err != nil {
		return story{}, err
	}
	// Content repeated for older programs stays so inside the copies.
	duplicate := false
	for node := scope.begin.Parent(); node != nil; node = node.Parent() {
		duplicate = duplicate || b.dialect.Duplicate(node)
	}
	s := story{name: scope.Part, tree: tree}
	for _, node := range scope.nodes() {
		if err := b.dialect.Check(node); err != nil {
			return story{}, err
		}
		b.collect(node, duplicate, &s.paragraphs)
	}
	return s, nil
}

// Repeater is what each format knows about repeating.
type Repeater interface {
	// SetImageIn, SetBlockIn and SetInlineIn are SetImage, SetBlock and
	// SetInline within a scope.
	SetImageIn(scope *Scope, name string, data []byte, style []lauda.ImageStyle) (int, error)
	SetBlockIn(scope *Scope, name string, build func(lauda.Container)) (int, error)
	SetInlineIn(scope *Scope, name string, build func(lauda.Paragraph)) (int, error)
	// IsRow reports whether a node is a table row.
	IsRow(node *xmltree.Node) bool
	// RowGroup returns the first and the last of the rows that are repeated
	// together with this one: itself, or those a vertical merge joins to it.
	// Both have the same parent.
	RowGroup(row *xmltree.Node) (first, last *xmltree.Node, err error)
	// CheckRepeated refuses content that cannot be copied.
	CheckRepeated(nodes []*xmltree.Node) error
	// CheckMarker refuses a paragraph of a block mark that cannot be removed.
	CheckMarker(paragraph *xmltree.Node) error
	// Renew gives a copy, other than the first, names and numbers of its own.
	Renew(part string, nodes []*xmltree.Node) error
	// RemoveMarker takes away the paragraph of a block mark.
	RemoveMarker(part string, paragraph *xmltree.Node) error
	// Discard drops what was written elsewhere for content that is given up,
	// such as a comment. It is called while the content is still in the tree.
	Discard(part string, node *xmltree.Node) error
	// Separate is called, after repeating, where content was copied or removed:
	// at is an XML comment standing there.
	Separate(part string, at *xmltree.Node) error
	// Tidy repairs what holds a place where content was removed.
	Tidy(part string, parent *xmltree.Node) error
}

// place is one thing to repeat.
type place struct {
	part        string
	original    []*xmltree.Node // what is copied
	open, close *xmltree.Node   // paragraphs of the block marks; nil for a row
	duplicate   bool
}

// first is the node the copies are put before.
func (p place) first() *xmltree.Node {
	if p.open != nil {
		return p.open
	}
	return p.original[0]
}

// RepeatRow does the work of lauda.Editor.RepeatRow.
func (b *Base) RepeatRow(format Repeater, scope *Scope, name string, times int, fill func(int, lauda.Fragment) error) (int, error) {
	name = b.markName(name)
	stories, err := b.stories(scope)
	if err != nil {
		return 0, err
	}
	var places []place
	seen := map[*xmltree.Node]bool{}
	for _, s := range stories {
		for _, p := range s.paragraphs {
			if !slices.ContainsFunc(b.marks(b.dialect.Pieces(p.node)), func(m mark) bool { return m.name == name }) {
				continue
			}
			row := p.node
			for row != nil && !format.IsRow(row) {
				row = row.Parent()
			}
			// A row around the scope is not part of it.
			if row == nil || seen[row] || !scope.holds(row) {
				continue
			}
			first, last, err := format.RowGroup(row)
			if err != nil {
				return 0, err
			}
			siblings := first.Parent().Children()
			group := slices.Clone(siblings[slices.Index(siblings, first) : slices.Index(siblings, last)+1])
			for _, node := range group {
				seen[node] = true // one place, however many rows hold the mark
			}
			places = append(places, place{part: s.name, original: group, duplicate: p.duplicate})
		}
	}
	// A row of a table inside a repeated row goes with the outer one.
	places = slices.DeleteFunc(places, func(p place) bool {
		for node := p.original[0].Parent(); node != nil; node = node.Parent() {
			if seen[node] {
				return true
			}
		}
		return false
	})
	return b.repeat(format, places, times, fill)
}

// RepeatBlock does the work of lauda.Editor.RepeatBlock.
func (b *Base) RepeatBlock(format Repeater, scope *Scope, name string, times int, fill func(int, lauda.Fragment) error) (int, error) {
	name = b.markName(name)
	stories, err := b.stories(scope)
	if err != nil {
		return 0, err
	}
	opening, closing := b.delimiters.mark(name), b.delimiters.mark("/"+name)
	unpaired := fmt.Errorf("%w: block %q without a matching %s and %s", lauda.ErrInvalidReference, name, opening, closing)
	var places []place
	for _, s := range stories {
		var open *paragraph
		for _, p := range s.paragraphs {
			switch strings.TrimSpace(read(b.dialect.Pieces(p.node))) {
			case opening:
				if open != nil {
					return 0, unpaired
				}
				open = &p
			case closing:
				if open == nil || open.node.Parent() == nil || open.node.Parent() != p.node.Parent() {
					return 0, unpaired
				}
				siblings := p.node.Parent().Children()
				from, to := slices.Index(siblings, open.node), slices.Index(siblings, p.node)
				found := place{part: s.name, open: open.node, close: p.node, duplicate: open.duplicate,
					original: slices.Clone(siblings[from+1 : to])}
				for _, marker := range []*xmltree.Node{found.open, found.close} {
					if err := format.CheckMarker(marker); err != nil {
						return 0, err
					}
				}
				places = append(places, found)
				open = nil
			}
		}
		if open != nil {
			return 0, unpaired
		}
	}
	return b.repeat(format, places, times, fill)
}

// repeat copies every place. Either all of them are replaced or none.
func (b *Base) repeat(format Repeater, places []place, times int, fill func(int, lauda.Fragment) error) (count int, err error) {
	if times < 0 {
		return 0, fmt.Errorf("%w: repeating %d times", lauda.ErrInvalidReference, times)
	}
	// Everything is checked before anything is touched.
	for _, p := range places {
		if err := format.CheckRepeated(p.original); err != nil {
			return 0, err
		}
	}

	var scopes []*Scope
	var starts []*xmltree.Node // a comment before the copies of each place
	done := false
	// A defer also runs if fill panics: the markers never stay in the tree.
	defer func() {
		// From the last one: taking a node out costs what comes after it.
		for _, scope := range slices.Backward(scopes) {
			if !done {
				for _, node := range slices.Clone(scope.nodes()) {
					if discardErr := format.Discard(scope.Part, node); err == nil {
						err = discardErr
					}
					node.Remove()
				}
			}
			scope.begin.Remove()
			scope.end.Remove()
			scope.closed = true
		}
		for _, start := range starts {
			start.Remove()
		}
	}()

	for _, p := range places {
		b.Changed(p.part)
		start := xmltree.NewComment("lauda:copies")
		p.first().InsertBefore(start)
		starts = append(starts, start)
		for i := range times {
			scope := &Scope{Part: p.part, begin: xmltree.NewComment("lauda:copy"), end: xmltree.NewComment("lauda:end")}
			p.first().InsertBefore(scope.begin)
			p.first().InsertBefore(scope.end)
			scopes = append(scopes, scope)

			var copies []*xmltree.Node
			for _, node := range p.original {
				copied := node.Clone()
				scope.end.InsertBefore(copied)
				copies = append(copies, copied)
			}
			if i > 0 {
				if err := format.Renew(p.part, copies); err != nil {
					return 0, err
				}
			}
			if fill != nil {
				if err := fill(i, &fragment{base: b, format: format, scope: scope}); err != nil {
					return 0, err
				}
			}
		}
	}
	done = true

	for _, p := range places {
		parent := p.first().Parent()
		for _, node := range p.original {
			node.Remove()
		}
		for _, marker := range []*xmltree.Node{p.open, p.close} {
			if marker != nil {
				if err := format.RemoveMarker(p.part, marker); err != nil {
					return count, err
				}
			}
		}
		if err := format.Tidy(p.part, parent); err != nil {
			return count, err
		}
		if !p.duplicate {
			count++
		}
	}
	for i, p := range places {
		if err := format.Separate(p.part, starts[i]); err != nil {
			return count, err
		}
	}
	for _, scope := range scopes {
		if err := format.Separate(scope.Part, scope.end); err != nil {
			return count, err
		}
	}
	return count, nil
}

// fragment is one copy, as seen by the function that fills it.
type fragment struct {
	seal.Seal
	base   *Base
	format Repeater
	scope  *Scope
}

var _ lauda.Fragment = (*fragment)(nil)

// open refuses a fragment kept after its function returned.
func (f *fragment) open() error {
	if f.scope.closed {
		return fmt.Errorf("%w: fragment used outside its fill function", lauda.ErrInvalidReference)
	}
	return nil
}

func (f *fragment) SetValue(name, value string) (int, error) {
	return f.SetValues(map[string]string{name: value})
}

func (f *fragment) SetValues(values map[string]string) (int, error) {
	if err := f.open(); err != nil {
		return 0, err
	}
	return f.base.setValues(f.scope, values)
}

func (f *fragment) SetImage(name string, data []byte, style ...lauda.ImageStyle) (int, error) {
	if err := f.open(); err != nil {
		return 0, err
	}
	return f.format.SetImageIn(f.scope, name, data, style)
}

func (f *fragment) SetBlock(name string, build func(lauda.Container)) (int, error) {
	if err := f.open(); err != nil {
		return 0, err
	}
	return f.format.SetBlockIn(f.scope, name, build)
}

func (f *fragment) SetInline(name string, build func(lauda.Paragraph)) (int, error) {
	if err := f.open(); err != nil {
		return 0, err
	}
	return f.format.SetInlineIn(f.scope, name, build)
}

func (f *fragment) RepeatRow(name string, times int, fill func(int, lauda.Fragment) error) (int, error) {
	if err := f.open(); err != nil {
		return 0, err
	}
	return f.base.RepeatRow(f.format, f.scope, name, times, fill)
}

func (f *fragment) RepeatBlock(name string, times int, fill func(int, lauda.Fragment) error) (int, error) {
	if err := f.open(); err != nil {
		return 0, err
	}
	return f.base.RepeatBlock(f.format, f.scope, name, times, fill)
}
