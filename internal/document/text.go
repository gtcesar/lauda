package document

// This file reads text and fills template marks. It works for both formats
// because each one describes its own XML through the Dialect interface.

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/xmltree"
)

// A mark is written ${name}. The name may hold any character but braces and "$".
var markPattern = regexp.MustCompile(`\$\{([^{}$]+)\}`)

// Barrier is a separator that nobody reads, used where a mark must not cross,
// such as the limit of a field. Text() leaves it out.
const Barrier = "\x1f"

// Piece is a stretch of a paragraph, in reading order.
type Piece struct {
	Node *xmltree.Node // text node that can be rewritten; nil for a separator
	Text string        // what the stretch reads as
	// Duplicate repeats content for older programs: it is filled like the rest
	// but is not read nor counted twice.
	Duplicate bool
}

// Dialect is what each format knows about its own XML.
type Dialect interface {
	// Stories lists the parts that hold text: body, headers, footers, notes.
	Stories() ([]string, error)
	// IsParagraph reports whether a node is a paragraph.
	IsParagraph(node *xmltree.Node) bool
	// Skip reports a subtree that must be ignored, such as deleted text.
	Skip(node *xmltree.Node) bool
	// Duplicate reports a subtree that repeats content for older programs. It
	// is filled like the rest but is not read twice.
	Duplicate(node *xmltree.Node) bool
	// Check refuses a part that would take too much memory to read.
	Check(root *xmltree.Node) error
	// Pieces breaks a paragraph into stretches, not entering other paragraphs.
	Pieces(paragraph *xmltree.Node) []Piece
	// Write puts a value in a text node, turning line breaks and tabs into the
	// elements of the format.
	Write(node *xmltree.Node, value string)
}

// paragraph is one paragraph found in a story.
type paragraph struct {
	node      *xmltree.Node
	duplicate bool
}

// story is a parsed part and its paragraphs.
type story struct {
	name       string
	tree       *xmltree.Document
	paragraphs []paragraph
}

// stories reads the paragraphs of the whole document, or only of a scope.
func (b *Base) stories(scope *Scope) ([]story, error) {
	if scope != nil {
		s, err := b.scoped(scope)
		return []story{s}, err
	}
	names, err := b.dialect.Stories()
	if err != nil {
		return nil, err
	}
	var stories []story
	for _, name := range names {
		tree, err := b.Tree(name)
		if err != nil {
			return nil, err
		}
		if err := b.dialect.Check(tree.Root()); err != nil {
			return nil, err
		}
		s := story{name: name, tree: tree}
		b.collect(tree.Root(), false, &s.paragraphs)
		stories = append(stories, s)
	}
	return stories, nil
}

// collect walks the tree gathering paragraphs, including the ones inside tables
// and text boxes.
func (b *Base) collect(node *xmltree.Node, duplicate bool, found *[]paragraph) {
	if node.Kind() != xmltree.ElementKind || b.dialect.Skip(node) {
		return
	}
	duplicate = duplicate || b.dialect.Duplicate(node)
	if b.dialect.IsParagraph(node) {
		*found = append(*found, paragraph{node: node, duplicate: duplicate})
	}
	for _, child := range node.Children() {
		b.collect(child, duplicate, found)
	}
}

func join(pieces []Piece) string {
	var text strings.Builder
	for _, piece := range pieces {
		text.WriteString(piece.Text)
	}
	return text.String()
}

// read joins what a person reads: no repeated content and no barriers.
func read(pieces []Piece) string {
	var text strings.Builder
	for _, piece := range pieces {
		if !piece.Duplicate && piece.Text != Barrier {
			text.WriteString(piece.Text)
		}
	}
	return text.String()
}

// Text returns the text of the document, one paragraph per line.
func (b *Base) Text() (string, error) {
	stories, err := b.stories(nil)
	if err != nil {
		return "", err
	}
	var lines []string
	for _, s := range stories {
		for _, p := range s.paragraphs {
			if !p.duplicate {
				lines = append(lines, read(b.dialect.Pieces(p.node)))
			}
		}
	}
	return strings.Join(lines, "\n"), nil
}

// PlainText returns the text of one paragraph, as it reads.
func (b *Base) PlainText(paragraph *xmltree.Node) string {
	// Too much to read: nothing, rather than part of it.
	if b.dialect.Check(paragraph) != nil {
		return ""
	}
	return read(b.dialect.Pieces(paragraph))
}

// Line returns the text of a paragraph on a single line.
func (b *Base) Line(paragraph *xmltree.Node) string {
	return strings.Join(strings.Fields(b.PlainText(paragraph)), " ")
}

// mark is a ${name} found in a paragraph.
type mark struct {
	name       string
	begin, end int  // position in the joined text
	duplicate  bool // in content repeated for older programs
}

// marks finds the marks of a paragraph that are not interrupted by a separator.
func marks(pieces []Piece) []mark {
	text := join(pieces)
	var found []mark
	for _, m := range markPattern.FindAllStringSubmatchIndex(text, -1) {
		if !crossesSeparator(pieces, m[0], m[1]) {
			found = append(found, mark{name: text[m[2]:m[3]], begin: m[0], end: m[1], duplicate: duplicateAt(pieces, m[0])})
		}
	}
	return found
}

// duplicateAt tells whether a position of the joined text is repeated content.
func duplicateAt(pieces []Piece, position int) bool {
	end := 0
	for _, piece := range pieces {
		if end += len(piece.Text); position < end {
			return piece.Duplicate
		}
	}
	return false
}

// Variables lists the mark names in the order they first appear.
func (b *Base) Variables() ([]string, error) {
	stories, err := b.stories(nil)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, s := range stories {
		for _, p := range s.paragraphs {
			for _, m := range marks(b.dialect.Pieces(p.node)) {
				if !slices.Contains(names, m.name) {
					names = append(names, m.name)
				}
			}
		}
	}
	return names, nil
}

// SetValue fills every ${name}. The name may be given with or without ${}.
func (b *Base) SetValue(name, value string) (int, error) {
	return b.SetValues(map[string]string{name: value})
}

// SetValues fills all marks in one pass, so a value that looks like a mark is
// never filled again. A mark given twice, as "x" and "${x}", with different
// values is refused and nothing is filled.
func (b *Base) SetValues(values map[string]string) (int, error) {
	return b.setValues(nil, values)
}

func (b *Base) setValues(scope *Scope, values map[string]string) (int, error) {
	byName := make(map[string]string, len(values))
	for name, value := range values {
		key := markName(name)
		if other, ok := byName[key]; ok && other != value {
			return 0, fmt.Errorf("%w: mark %q given two values", lauda.ErrInvalidReference, key)
		}
		byName[key] = value
	}

	stories, err := b.stories(scope)
	if err != nil {
		return 0, err
	}
	total := 0
	for _, s := range stories {
		for _, p := range s.paragraphs {
			n, changed := b.fill(p.node, byName)
			if !changed {
				continue
			}
			b.Changed(s.name)
			if !p.duplicate {
				total += n
			}
		}
	}
	return total, nil
}

// markName accepts a name written with or without ${}.
func markName(name string) string {
	if inner, ok := strings.CutPrefix(name, "${"); ok {
		return strings.TrimSuffix(inner, "}")
	}
	return name
}

// Writer puts a value in a text node.
type Writer func(node *xmltree.Node, value string)

// ReplaceMarks removes every ${name} and calls place so the format can put
// something other than text there. place receives the text node where the mark
// starts, not yet changed, and the text that stays before and after it. The
// text before has to be written in that node, with write. It returns how many
// marks were replaced.
func (b *Base) ReplaceMarks(scope *Scope, name string, place func(part string, node *xmltree.Node, before, after string, write Writer) error) (int, error) {
	name = markName(name)
	stories, err := b.stories(scope)
	if err != nil {
		return 0, err
	}
	total := 0
	for _, s := range stories {
		for _, p := range s.paragraphs {
			for c := b.cutter(p.node, name); c.left() > 0; {
				node, before, after, write, duplicate := c.last()
				b.Changed(s.name)
				if err := place(s.name, node, before, after, write); err != nil {
					return total, err
				}
				if !p.duplicate && !duplicate {
					total++
				}
			}
		}
	}
	return total, nil
}

// cutter takes the marks of one name out of a paragraph, from the last to the
// first. The paragraph is read only once, however many marks it has: what is
// still to be cut is always before what has changed.
type cutter struct {
	base   *Base
	pieces []Piece
	starts []int // where each piece starts in the joined text
	marks  []mark
}

func (b *Base) cutter(paragraph *xmltree.Node, name string) *cutter {
	c := &cutter{base: b, pieces: b.dialect.Pieces(paragraph)}
	c.marks = slices.DeleteFunc(marks(c.pieces), func(m mark) bool { return m.name != name })
	if len(c.marks) == 0 {
		return c
	}
	at := 0
	for _, piece := range c.pieces {
		c.starts = append(c.starts, at)
		at += len(piece.Text)
	}
	return c
}

// left is how many marks are still there.
func (c *cutter) left() int { return len(c.marks) }

// last takes out the last mark. It removes the part of it that continues into
// other stretches and leaves the first one, node, to the caller, who writes
// the text before the mark with write.
func (c *cutter) last() (node *xmltree.Node, before, after string, write Writer, duplicate bool) {
	m := c.marks[len(c.marks)-1]
	c.marks = c.marks[:len(c.marks)-1]
	node, before, after = c.base.split(c.pieces, m)

	// The piece where the mark starts, the last one that matters from now on.
	i, found := slices.BinarySearch(c.starts, m.begin)
	if !found {
		i--
	}
	for len(c.pieces[i].Text) == 0 {
		i--
	}
	c.pieces[i].Text = before
	c.pieces, c.starts = c.pieces[:i+1], c.starts[:i+1]

	// While another mark is in the same node, the node must stay one: writing
	// spaces and breaks as the format wants them would split it.
	write = c.base.dialect.Write
	if n := len(c.marks); n > 0 && c.marks[n-1].end > c.starts[i] {
		write = (*xmltree.Node).SetText
	}
	return node, before, after, write, m.duplicate
}

// split takes a mark apart from the stretches that follow the one it starts in.
func (b *Base) split(pieces []Piece, m mark) (node *xmltree.Node, before, after string) {
	start := 0
	for _, piece := range pieces {
		end := start + len(piece.Text)
		from, to := max(m.begin, start), min(m.end, end)
		if from < to {
			if node == nil {
				node, before, after = piece.Node, piece.Text[:from-start], piece.Text[to-start:]
			} else {
				b.dialect.Write(piece.Node, piece.Text[to-start:])
			}
		}
		start = end
	}
	return node, before, after
}

// Mark describes a paragraph whose whole text is one mark.
type Mark struct {
	Part      string
	Node      *xmltree.Node
	Duplicate bool
}

// Alone finds the paragraphs that contain nothing but ${name}.
func (b *Base) Alone(scope *Scope, name string) ([]Mark, error) {
	name = markName(name)
	stories, err := b.stories(scope)
	if err != nil {
		return nil, err
	}
	var found []Mark
	for _, s := range stories {
		for _, p := range s.paragraphs {
			if strings.TrimSpace(read(b.dialect.Pieces(p.node))) == "${"+name+"}" {
				found = append(found, Mark{Part: s.name, Node: p.node, Duplicate: p.duplicate})
			}
		}
	}
	return found, nil
}

// fill replaces the marks of one paragraph and tells how many it counts and
// whether anything was written. Editors often split "${name}" into
// several stretches, so the search runs on the joined text: the value goes into
// the stretch where the mark starts (keeping its formatting) and the rest of the
// mark is cut from the following ones.
func (b *Base) fill(node *xmltree.Node, values map[string]string) (count int, changed bool) {
	pieces := b.dialect.Pieces(node)
	var edits []edit
	for _, m := range marks(pieces) {
		value, wanted := values[m.name]
		if !wanted {
			continue
		}
		edits = append(edits, edit{begin: m.begin, end: m.end, value: value})
		if !m.duplicate {
			count++
		}
	}
	b.apply(pieces, edits)
	return count, len(edits) > 0
}

// edit replaces a stretch of the joined text of a paragraph.
type edit struct {
	begin, end int
	value      string
}

// apply makes the edits, given in reading order. Each value goes into the
// stretch where its edit starts.
func (b *Base) apply(pieces []Piece, edits []edit) {
	// Where each piece starts and ends inside the joined text.
	starts := make([]int, len(pieces)+1)
	current := make([]string, len(pieces))
	for i, piece := range pieces {
		starts[i+1] = starts[i] + len(piece.Text)
		current[i] = piece.Text
	}
	dirty := make([]bool, len(pieces))

	// From the last to the first, so earlier positions stay valid.
	for _, e := range slices.Backward(edits) {
		first := true
		for i := range pieces {
			from, to := max(e.begin, starts[i]), min(e.end, starts[i+1])
			if from >= to {
				continue
			}
			insert := ""
			if first {
				insert, first = e.value, false
			}
			current[i] = current[i][:from-starts[i]] + insert + current[i][to-starts[i]:]
			dirty[i] = true
		}
	}

	for i, piece := range pieces {
		if dirty[i] {
			b.dialect.Write(piece.Node, current[i])
		}
	}
}

// crossesSeparator: a mark interrupted by a break, tab or field is not a mark.
func crossesSeparator(pieces []Piece, begin, end int) bool {
	start := 0
	for _, piece := range pieces {
		next := start + len(piece.Text)
		if piece.Node == nil && start < end && next > begin {
			return true
		}
		start = next
	}
	return false
}
