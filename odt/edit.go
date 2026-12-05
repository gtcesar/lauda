package odt

// Changing what a document already has: removing a block, writing beside it
// and changing a paragraph.

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/document"
	"github.com/gtcesar/lauda/internal/xmltree"
)

func isParagraph(node *xmltree.Node) bool {
	name := textName(node)
	return name == "p" || name == "h"
}

func isTable(node *xmltree.Node) bool { return node.Is("table:table") }

// attached refuses a block that is no longer in the document. It also refuses
// what only looks like one, such as the paragraph given by SetInline.
func (b *builder) attached(node *xmltree.Node, kind func(*xmltree.Node) bool) error {
	if err := b.doc.core.Attached(b.part, node); err != nil {
		return err
	}
	if !kind(node) {
		return fmt.Errorf("%w: not a block of the document", lauda.ErrInvalidReference)
	}
	return nil
}

// Remove takes the paragraph out of the document. See lauda.Block.
func (p *paragraph) Remove() error { return p.remove(p.node, isParagraph) }

// Remove takes the table out of the document. See lauda.Block.
func (t *table) Remove() error { return t.remove(t.node, isTable) }

// Before writes right before the paragraph.
func (p *paragraph) Before() (lauda.Container, error) { return p.beside(p.node, isParagraph, false) }

// After writes right after the paragraph.
func (p *paragraph) After() (lauda.Container, error) { return p.beside(p.node, isParagraph, true) }

// Before writes right before the table.
func (t *table) Before() (lauda.Container, error) { return t.beside(t.node, isTable, false) }

// After writes right after the table.
func (t *table) After() (lauda.Container, error) { return t.beside(t.node, isTable, true) }

func (b *builder) beside(node *xmltree.Node, kind func(*xmltree.Node) bool, after bool) (lauda.Container, error) {
	if err := b.attached(node, kind); err != nil {
		return nil, err
	}
	// A numbered paragraph holds exactly one: new content goes outside it.
	if textName(node.Parent()) == "numbered-paragraph" {
		node = node.Parent()
	}
	own := &builder{doc: b.doc, part: b.part, root: b.root}
	return &container{builder: own, parent: node.Parent(), place: true,
		anchor: &document.Anchor{Node: node, After: after}}, nil
}

// insert adds a block beside the anchor of the container.
func (c *container) insert(block *xmltree.Node) {
	if err := c.doc.core.Attached(c.part, c.anchor.Node); err != nil {
		c.doc.core.Fail(err)
		return
	}
	// A list item only holds paragraphs and lists. The block is still outside
	// the tree, where it can only be known by the name as written.
	if name := textName(c.parent); (name == "list-item" || name == "list-header") &&
		!block.Is("text:p") && !block.Is("text:h") && !block.Is("text:list") {
		c.doc.core.Fail(fmt.Errorf("%w: a table inside a list item", lauda.ErrUnsupported))
		return
	}
	// A section starts at its first block: what goes before that one takes
	// over the start.
	var top, start *xmltree.Node
	if !c.anchor.After {
		if top = bodyBlock(c.anchor.Node); top != nil {
			if first := firstParagraph(top); first != nil && c.breakOf(first) != "" {
				start = first
			}
		}
	}
	c.anchor.Insert(block)
	if start != nil {
		head := top
		if block.Parent() == top.Parent() {
			head = block
		}
		if first := firstParagraph(head); first != nil && first != start {
			c.moveBreak(start, first)
			c.dropBreak(start)
			if c.doc.pending == start {
				c.doc.pending = nil
			}
		}
	}
	c.doc.core.Changed(c.part)
}

// bodyBlock is the block of the body that is, or holds, the node, or nil.
func bodyBlock(node *xmltree.Node) *xmltree.Node {
	for ; node.Parent() != nil; node = node.Parent() {
		if node.Parent().Is("office:text") {
			return node
		}
	}
	return nil
}

// previousElement is the element before a node, or nil.
func previousElement(node *xmltree.Node) *xmltree.Node {
	var found *xmltree.Node
	for _, sibling := range node.Parent().Children() {
		if sibling == node {
			break
		}
		if sibling.Kind() == xmltree.ElementKind {
			found = sibling
		}
	}
	return found
}

// Elements that only make sense around paragraphs.
var listWrappers = map[string]bool{
	"list": true, "list-item": true, "list-header": true, "numbered-paragraph": true,
}

// What a list may hold besides its content.
var listDecorations = map[string]bool{"number": true, "soft-page-break": true}

// lost names what would disappear with the content and not be missed until
// later, or "".
func (b *builder) lost(node *xmltree.Node) string {
	if what := holds(node); what != "" {
		return what
	}
	if isTable(node) && b.breakOf(node) != "" {
		return "the start of a new page style"
	}
	return b.uncopiable([]*xmltree.Node{node})
}

// breaksTable reports a table that asks for a new page before it.
func (b *builder) breaksTable(node *xmltree.Node) bool {
	style := b.styleOf(node)
	if style == nil {
		return false
	}
	props := childElement(style, "style:table-properties")
	if props == nil {
		return false
	}
	value, _ := props.Attr("fo:break-before")
	return value == "page" || value == "column"
}

func (b *builder) remove(node *xmltree.Node, kind func(*xmltree.Node) bool) error {
	if err := b.attached(node, kind); err != nil {
		return err
	}
	if what := b.lost(node); what != "" {
		return fmt.Errorf("%w: cannot remove content that holds %s", lauda.ErrUnsupported, what)
	}
	b.doc.bookmarks = nil // read again, without the ones just dropped
	b.doc.core.Changed(b.part)

	// A page break stays, on an empty paragraph.
	var keep *xmltree.Node
	switch {
	case isParagraph(node) && b.breaksBefore(node):
		// The break alone: borders or a background would show on the empty line.
		kind, _ := childElement(b.styleOf(node), "style:paragraph-properties").Attr("fo:break-before")
		props := b.el("style:paragraph-properties", "fo:break-before", kind)
		keep = b.el("text:p", "text:style-name", b.auto("paragraph", b.standard(), []*xmltree.Node{props}))
	case isTable(node) && b.breaksTable(node):
		keep = b.paragraphElement(lauda.ParagraphStyle{PageBreakBefore: true}, 0)
	}
	if keep != nil {
		node.ReplaceWith(keep)
		b.doc.core.Removed(node)
		return nil
	}

	// A list or an item left empty goes with its content.
	unit := node
	for parent := unit.Parent(); listWrappers[textName(parent)] && !slices.ContainsFunc(parent.Children(),
		func(child *xmltree.Node) bool {
			return child != unit && child.Kind() == xmltree.ElementKind && !listDecorations[textName(child)]
		}); parent = unit.Parent() {
		unit = parent
	}
	unit.Remove()
	b.doc.core.Removed(unit)
	return b.relinkLists(unit)
}

// relinkLists mends the lists that went on counting from one that was removed.
func (b *builder) relinkLists(removed *xmltree.Node) error {
	// The id of each list removed, and the list it was itself continuing.
	gone := map[string]string{}
	removed.Walk(func(node *xmltree.Node) bool {
		if id, ok := node.Attr("xml:id"); ok && node.Name().Local == "list" {
			previous, _ := node.Attr(node.Name().Prefix + ":continue-list")
			gone[id] = previous
		}
		return true
	})
	if len(gone) == 0 {
		return nil
	}
	tree, err := b.doc.core.Tree(b.part)
	if err != nil {
		return err
	}
	tree.Root().Walk(func(node *xmltree.Node) bool {
		if textName(node) != "list" {
			return true
		}
		attribute := node.Name().Prefix + ":continue-list"
		id, ok := node.Attr(attribute)
		for seen := 0; ok && seen <= len(gone); seen++ {
			previous, removed := gone[id]
			if !removed {
				node.SetAttr(attribute, id)
				return true
			}
			id, ok = previous, previous != ""
		}
		node.RemoveAttr(attribute)
		return true
	})
	return nil
}

// Replace changes text keeping the formatting. See lauda.Paragraph.
func (p *paragraph) Replace(old, new string) (int, error) {
	if err := p.attached(p.node, isParagraph); err != nil {
		return 0, err
	}
	return p.doc.core.Replace(p.part, p.node, old, new)
}

// knownStyle returns a style of the document, or nil for no name.
func (b *builder) knownStyle(name string, character bool) (*styleEntry, error) {
	if name == "" {
		return nil, nil
	}
	found, err := b.doc.findStyle(name, character)
	if err == nil && found == nil {
		err = fmt.Errorf("%w: %q", lauda.ErrUnknownStyle, name)
	}
	return found, err
}

// formattingOf lists the styles of the spans around the first text, from the
// outer one to the inner one.
func formattingOf(paragraph *xmltree.Node) (names []string) {
	var text *xmltree.Node
	paragraph.Walk(func(node *xmltree.Node) bool {
		if text == nil && node.Kind() == xmltree.TextKind && strings.TrimSpace(node.Text()) != "" {
			text = node
		}
		return text == nil && textName(node) != "a"
	})
	var from *xmltree.Node
	if text != nil {
		from = text.Parent()
	} else {
		// An empty paragraph may keep its spans.
		paragraph.Walk(func(node *xmltree.Node) bool {
			if textName(node) == "span" {
				from = node
			}
			return node == paragraph || textName(node) == "span"
		})
	}
	for node := from; node != nil && node != paragraph; node = node.Parent() {
		if textName(node) == "span" {
			names = append(names, attributeOf(node, "style-name"))
		}
	}
	slices.Reverse(names)
	return names
}

// SetText puts text in the place of the content. See lauda.Paragraph.
func (p *paragraph) SetText(text string, style ...lauda.TextStyle) error {
	if err := p.attached(p.node, isParagraph); err != nil {
		return err
	}
	s := document.First(style)
	if err := document.CheckText(s); err != nil {
		return err
	}
	if _, err := p.knownStyle(s.Style, true); err != nil {
		return err
	}
	what := holds(p.node)
	if what == "" {
		what = halves([]*xmltree.Node{p.node})
	}
	if what != "" {
		return fmt.Errorf("%w: cannot replace content that holds %s", lauda.ErrUnsupported, what)
	}

	// Bookmarks stay around the new text.
	var starts, ends []*xmltree.Node
	p.node.Walk(func(node *xmltree.Node) bool {
		switch textName(node) {
		case "bookmark", "bookmark-start", "reference-mark", "reference-mark-start":
			starts = append(starts, node)
		case "bookmark-end", "reference-mark-end":
			ends = append(ends, node)
		}
		return true
	})
	formatting := formattingOf(p.node)
	for _, node := range slices.Concat(p.node.Children(), starts, ends) {
		node.Remove()
	}
	p.node.Append(starts...)
	if text != "" {
		target := p.node
		for _, name := range formatting {
			span := p.el("text:span", "text:style-name", name)
			target.Append(span)
			target = span
		}
		(&paragraph{builder: p.builder, node: target}).AddText(text, s)
	}
	p.node.Append(ends...)
	p.doc.core.Changed(p.part)
	return nil
}

// Attributes only a heading has.
var headingAttributes = []string{
	"outline-level", "restart-numbering", "start-value", "is-list-header",
}

// inComment reports a node that is, or is inside, a comment.
func inComment(node *xmltree.Node) bool {
	for ; node != nil; node = node.Parent() {
		if officeElement(node) == "annotation" {
			return true
		}
	}
	return false
}

// SetStyle changes the formatting of the paragraph. See lauda.Paragraph.
func (p *paragraph) SetStyle(style lauda.ParagraphStyle) error {
	if err := p.attached(p.node, isParagraph); err != nil {
		return err
	}
	if err := document.CheckParagraph(style); err != nil {
		return err
	}
	named, err := p.knownStyle(style.Style, false)
	if err != nil {
		return err
	}
	if document.Unstyled(style) {
		return nil
	}

	// A paragraph formatted by hand points to a style made for it, which has
	// the named style as its parent.
	current := attributeOf(p.node, "style-name")
	own := namedChild(childElement(p.root, "office:automatic-styles"), "style:style", current)
	if own != nil {
		if family, _ := own.Attr("style:family"); family != "paragraph" {
			own = nil
		}
	}
	parent := current
	if own != nil {
		parent, _ = own.Attr("style:parent-style-name")
	}
	if named != nil {
		parent = named.ID
	}

	wanted := style
	wanted.Style = ""
	props := p.el("style:paragraph-properties")
	var others []*xmltree.Node
	var attrs []string
	if own != nil {
		for _, child := range own.Children() {
			switch {
			case child.Is("style:paragraph-properties"):
				props = child.Clone()
				props.OnePrefix(child, "fo", "style")
			case child.Kind() == xmltree.ElementKind:
				others = append(others, child.Clone())
			}
		}
		for _, a := range own.Attrs() {
			switch a.Name.String() {
			case "style:name", "style:family", "style:parent-style-name":
			default:
				attrs = append(attrs, a.Name.String(), a.Value)
			}
		}
	}
	// The indent the tab stops are counted from: the one the paragraph has now.
	indent := p.indentOf(parent)
	if value, ok := props.Attr("fo:margin-left"); ok {
		indent = parseLength(value)
	}
	before := p.indentOf(current)
	mergeProperties(props, p.paragraphProps(wanted, indent))
	after := p.indentOf(parent)
	if value, ok := props.Attr("fo:margin-left"); ok {
		after = parseLength(value)
	}
	// Tab stops that were not asked for stay where they are on the page.
	if len(style.Tabs) == 0 && before != after && p.doc.tabsFromIndent() {
		inherited := ""
		if named == nil {
			inherited = parent
		}
		p.moveTabs(props, inherited, before-after)
	}
	name := parent
	if len(props.Attrs())+len(props.Children())+len(others)+len(attrs) > 0 {
		if own == nil && parent == "" {
			parent = p.standard()
		}
		name = p.auto("paragraph", parent, append([]*xmltree.Node{props}, others...), attrs...)
	}
	if name == "" {
		p.node.RemoveAttr(p.node.Name().Prefix + ":style-name")
	} else {
		p.node.SetAttr(p.node.Name().Prefix+":style-name", name)
	}

	// A heading is another element here, not only a style.
	if named != nil {
		prefix := p.node.Name().Prefix + ":"
		switch {
		case named.level > 0 && !inComment(p.node): // a comment has no headings
			p.node.Rename(prefix + "h")
			p.node.SetAttr(prefix+"outline-level", strconv.Itoa(named.level))
		case textName(p.node) == "h":
			for _, attribute := range headingAttributes {
				p.node.RemoveAttr(prefix + attribute)
			}
			p.node.Rename(prefix + "p")
		}
	}
	p.doc.core.Changed(p.part)
	return nil
}
