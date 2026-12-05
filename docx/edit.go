package docx

// Changing what a document already has: removing a block, writing beside it
// and changing a paragraph.

import (
	"fmt"
	"slices"
	"strings"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/document"
	"github.com/gtcesar/lauda/internal/xmltree"
)

// attached refuses a block that is no longer in the document. It also refuses
// what only looks like one, such as the paragraph given by SetInline.
func (b *builder) attached(node *xmltree.Node, kind string) error {
	if err := b.doc.core.Attached(b.part, node); err != nil {
		return err
	}
	if word(node) != kind {
		return fmt.Errorf("%w: not a block of the document", lauda.ErrInvalidReference)
	}
	return nil
}

// lost names what would disappear with the content and not be missed until
// later, or "".
func lost(node *xmltree.Node) string {
	if what := holds(node); what != "" {
		return what
	}
	return uncopiable([]*xmltree.Node{node})
}

// Remove takes the paragraph out of the document. See lauda.Block.
func (p *paragraph) Remove() error { return p.remove(p.node, "p") }

// Remove takes the table out of the document. See lauda.Block.
func (t *table) Remove() error { return t.remove(t.node, "tbl") }

// Before writes right before the paragraph.
func (p *paragraph) Before() (lauda.Container, error) { return p.beside(p.node, "p", false) }

// After writes right after the paragraph.
func (p *paragraph) After() (lauda.Container, error) { return p.beside(p.node, "p", true) }

// Before writes right before the table.
func (t *table) Before() (lauda.Container, error) { return t.beside(t.node, "tbl", false) }

// After writes right after the table.
func (t *table) After() (lauda.Container, error) { return t.beside(t.node, "tbl", true) }

func (b *builder) beside(node *xmltree.Node, kind string, after bool) (lauda.Container, error) {
	if err := b.attached(node, kind); err != nil {
		return nil, err
	}
	own := &builder{doc: b.doc, part: b.part, prefix: b.prefix}
	return &container{builder: own, parent: node.Parent(), place: true,
		anchor: &document.Anchor{Node: node, After: after}}, nil
}

// insert adds a block beside the anchor of the container. ending is the end of
// a section that has to stay after the blocks added, if any.
func (c *container) insert(block, ending *xmltree.Node) {
	if err := c.doc.core.Attached(c.part, c.anchor.Node); err != nil {
		c.doc.core.Fail(err)
		return
	}
	// What follows the last paragraph of a section is still part of it.
	if ending == nil && c.anchor.After {
		ending = sectionOf(c.anchor.Node)
	}
	c.anchor.Insert(block)
	isTable := word(block) == "tbl"
	// Without a paragraph between them, Word takes two tables for one.
	if previous := neighbour(block, -1); isTable && previous != nil && word(previous) == "tbl" {
		block.InsertBefore(c.el("p"))
	}
	next := neighbour(block, 1)
	if next == nil && word(block) != "p" && endsWithParagraph(block.Parent()) ||
		isTable && next != nil && word(next) == "tbl" ||
		// Only a paragraph can end a section.
		ending != nil && word(block) != "p" {
		c.placeholder = c.el("p")
		block.InsertAfter(c.placeholder)
	}
	if ending != nil {
		last := block
		if word(block) != "p" {
			last = c.placeholder
		}
		c.endSection(last, ending)
	}
	c.doc.core.Changed(c.part)
}

// endSection makes the paragraph the last one of the section described by the
// w:sectPr, which is taken from where it was.
func (b *builder) endSection(paragraph, section *xmltree.Node) {
	old := section.Parent()
	section.Remove()
	if old != nil && len(old.Children()) == 0 {
		old.Remove()
	}
	props := childNamed(paragraph, "pPr")
	if props == nil {
		props = b.el("pPr")
		paragraph.Prepend(props)
	}
	if change := childNamed(props, "pPrChange"); change != nil {
		change.InsertBefore(section)
	} else {
		props.Append(section)
	}
}

// neighbour is the previous (-1) or next (1) element that takes room on the
// page, skipping marks such as those of bookmarks.
func neighbour(node *xmltree.Node, step int) *xmltree.Node {
	siblings := node.Parent().Children()
	for i := slices.Index(siblings, node) + step; i >= 0 && i < len(siblings); i += step {
		switch name := word(siblings[i]); {
		case siblings[i].Kind() != xmltree.ElementKind:
		case strings.HasPrefix(name, "bookmark") || name == "proofErr" || name == "sectPr" || name == "tcPr":
		default:
			return siblings[i]
		}
	}
	return nil
}

// endsWithParagraph reports the places whose last block has to be a paragraph.
func endsWithParagraph(node *xmltree.Node) bool {
	switch word(node) {
	case "tc", "hdr", "ftr", "txbxContent", "footnote", "endnote", "comment":
		return true
	}
	return false
}

// Wrappers around blocks that make no sense empty.
var blockWrappers = map[string]bool{
	"sdt": true, "sdtContent": true, "customXml": true, "ins": true, "moveTo": true, "smartTag": true,
}

// onlyContent reports whether the wrapper holds nothing but the node, apart
// from its own properties.
func onlyContent(wrapper, node *xmltree.Node) bool {
	return !slices.ContainsFunc(wrapper.Children(), func(child *xmltree.Node) bool {
		return child != node && child.Kind() == xmltree.ElementKind && !strings.HasSuffix(word(child), "Pr")
	})
}

func (b *builder) remove(node *xmltree.Node, kind string) error {
	if err := b.attached(node, kind); err != nil {
		return err
	}
	if what := lost(node); what != "" {
		return fmt.Errorf("%w: cannot remove content that holds %s", lauda.ErrUnsupported, what)
	}
	if kind == "p" {
		keepPageBreak(b, node)
	}
	// A wrapper left empty goes with its content.
	unit := node
	for parent := unit.Parent(); blockWrappers[word(parent)] && onlyContent(parent, unit); parent = unit.Parent() {
		unit = parent
	}
	parent := unit.Parent()
	previous, next := neighbour(unit, -1), neighbour(unit, 1)
	// Without a paragraph between them, Word takes two tables for one.
	if previous != nil && next != nil && word(previous) == "tbl" && word(next) == "tbl" {
		unit.InsertBefore(b.el("p"))
	}
	unit.Remove()
	b.doc.core.Removed(unit)
	b.doc.bookmarks = nil // read again, without the ones just dropped
	b.doc.core.Changed(b.part)
	return repeater{b.doc}.Tidy(b.part, parent)
}

// Replace changes text keeping the formatting. See lauda.Paragraph.
func (p *paragraph) Replace(old, new string) (int, error) {
	if err := p.attached(p.node, "p"); err != nil {
		return 0, err
	}
	return p.doc.core.Replace(p.part, p.node, old, new)
}

// knownStyle refuses a style the document does not have.
func (b *builder) knownStyle(name string, character bool) error {
	if name == "" {
		return nil
	}
	found, err := b.doc.findStyle(name, character)
	if err == nil && found == nil {
		err = fmt.Errorf("%w: %q", lauda.ErrUnknownStyle, name)
	}
	return err
}

// textRuns lists the runs with text, outside of links.
func textRuns(paragraph *xmltree.Node) (runs []*xmltree.Node) {
	paragraph.Walk(func(node *xmltree.Node) bool {
		if word(node) == "r" && childNamed(node, "t") != nil {
			runs = append(runs, node)
		}
		return word(node) != "hyperlink" && word(node) != "pPr"
	})
	return runs
}

// SetText puts text in the place of the content. See lauda.Paragraph.
func (p *paragraph) SetText(text string, style ...lauda.TextStyle) error {
	if err := p.attached(p.node, "p"); err != nil {
		return err
	}
	s := first(style)
	if err := document.CheckText(s); err != nil {
		return err
	}
	if err := p.knownStyle(s.Style, true); err != nil {
		return err
	}
	var content []*xmltree.Node // everything but the properties
	for _, child := range p.node.Children() {
		if word(child) != "pPr" {
			content = append(content, child)
		}
	}
	what := holds(p.node)
	if what == "" {
		what = uncopiable(content)
	}
	var starts, ends []*xmltree.Node // bookmarks stay around the new text
	p.node.Walk(func(node *xmltree.Node) bool {
		switch word(node) {
		case "sdt":
			if what == "" {
				what = "a content control"
			}
		case "bookmarkStart":
			starts = append(starts, node)
		case "bookmarkEnd":
			ends = append(ends, node)
		}
		return true
	})
	if what != "" {
		return fmt.Errorf("%w: cannot replace content that holds %s", lauda.ErrUnsupported, what)
	}

	// The formatting of the first text; an empty paragraph keeps its own for
	// what is typed in it.
	var base *xmltree.Node
	if runs := textRuns(p.node); len(runs) > 0 {
		base = childNamed(runs[0], "rPr")
	} else {
		base = childNamed(childNamed(p.node, "pPr"), "rPr")
	}
	var run *xmltree.Node
	if text != "" {
		p.AddText(text, s)
		children := p.node.Children()
		run = children[len(children)-1]
		// While the old content is in the tree, so that base is understood.
		if base != nil {
			if err := (inliner{p.doc}).merge(base, run); err != nil {
				return err
			}
		}
	}
	for _, node := range append(content, starts...) {
		node.Remove()
	}
	for _, node := range ends {
		node.Remove()
	}
	if run != nil {
		run.Remove()
		starts = append(starts, run)
	}
	p.node.Append(starts...)
	p.node.Append(ends...)
	p.doc.core.Changed(p.part)
	return nil
}

// The order the schema asks for inside w:pPr.
var paragraphOrder = []string{
	"pStyle", "keepNext", "keepLines", "pageBreakBefore", "framePr", "widowControl", "numPr",
	"suppressLineNumbers", "pBdr", "shd", "tabs", "suppressAutoHyphens", "kinsoku", "wordWrap",
	"overflowPunct", "topLinePunct", "autoSpaceDE", "autoSpaceDN", "bidi", "adjustRightInd",
	"snapToGrid", "spacing", "ind", "contextualSpacing", "mirrorIndents", "suppressOverlap", "jc",
	"textDirection", "textAlignment", "textboxTightWrap", "outlineLvl", "divId", "cnfStyle", "rPr",
	"sectPr", "pPrChange",
}

// Attributes that would win over the one just set.
var overrides = map[string][]string{
	"before":    {"beforeLines", "beforeAutospacing"},
	"after":     {"afterLines", "afterAutospacing"},
	"left":      {"start", "startChars", "leftChars"},
	"right":     {"end", "endChars", "rightChars"},
	"firstLine": {"hanging", "firstLineChars", "hangingChars"},
	"hanging":   {"firstLine", "firstLineChars", "hangingChars"},
}

// SetStyle changes the formatting of the paragraph. See lauda.Paragraph.
func (p *paragraph) SetStyle(style lauda.ParagraphStyle) error {
	if err := p.attached(p.node, "p"); err != nil {
		return err
	}
	if err := document.CheckParagraph(style); err != nil {
		return err
	}
	if err := p.knownStyle(style.Style, false); err != nil {
		return err
	}
	wanted := p.paragraphProps(style).Children()
	if len(wanted) == 0 {
		return nil
	}
	props := childNamed(p.node, "pPr")
	if props == nil {
		props = p.el("pPr")
		p.node.Prepend(props)
	}
	for _, next := range wanted {
		name := next.Name().Local
		switch old := childNamed(props, name); {
		case old == nil:
			document.InsertAfterAny(props, next, paragraphOrder[:slices.Index(paragraphOrder, name)])
		case name == "spacing" || name == "ind":
			// Only what was asked: the rest of the element stays.
			old.OnePrefix(old, strings.TrimSuffix(p.prefix, ":"))
			for _, a := range next.Attrs() {
				for _, other := range overrides[a.Name.Local] {
					old.RemoveAttr(p.prefix + other)
				}
				old.SetAttr(a.Name.String(), a.Value)
			}
		case name == "pBdr":
			mergeBorders(old, next)
		default:
			old.ReplaceWith(next)
		}
	}
	p.doc.core.Changed(p.part)
	return nil
}
