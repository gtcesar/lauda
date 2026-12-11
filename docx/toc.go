package docx

// The table of contents. Word keeps it as a field, TOC, whose result is stored
// in the file: one paragraph per heading, linking to a bookmark placed on it.
// The entries are written when the document is saved. Page numbers are left for
// the editor, the only one that knows where each page ends.

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/document"
	"github.com/gtcesar/lauda/internal/xmltree"
)

type toc struct {
	builder *builder
	content *xmltree.Node // the w:sdtContent that holds everything
	style   lauda.TOCStyle
	title   string   // id of the style of the title
	levels  []string // id of the entry style of each level, from MinLevel
}

// AddTOC appends a table of contents.
func (c *container) AddTOC(style ...lauda.TOCStyle) {
	d := c.doc
	s, err := document.Levels(first(style))
	if err != nil {
		d.core.Fail(err)
		return
	}
	t := &toc{builder: c.builder, style: s}
	if s.Title != "" {
		t.title, err = d.ensureStyle(lauda.NamedStyle{
			Name:      "TOC Heading",
			Paragraph: lauda.ParagraphStyle{KeepNext: true, SpaceAfter: lauda.Pt(6)},
			Text:      lauda.TextStyle{Bold: true, Size: 14},
		})
	}
	for level := s.MinLevel; level <= s.MaxLevel && err == nil; level++ {
		var id string
		// "toc 1" is the name Word gives to the entries of the first level.
		id, err = d.ensureStyle(lauda.NamedStyle{
			Name: "toc " + strconv.Itoa(level),
			Paragraph: lauda.ParagraphStyle{
				IndentLeft: lauda.Pt(float64(11 * (level - 1))), SpaceAfter: lauda.Pt(4),
			},
		})
		t.levels = append(t.levels, id)
	}
	if err != nil {
		d.core.Fail(err)
		return
	}

	// The wrapper tells Word this is a table of contents, so it offers to
	// update it.
	wrapper, props, object := c.el("sdt"), c.el("sdtPr"), c.el("docPartObj")
	object.Append(c.el("docPartGallery", "val", "Table of Contents"), c.el("docPartUnique"))
	props.Append(object)
	t.content = c.el("sdtContent")
	t.content.Append(c.el("p"))
	wrapper.Append(props, t.content)
	c.add(wrapper)
	d.core.BeforeSave(t.build)
}

type heading struct {
	node  *xmltree.Node
	level int
	text  string
}

// outlineLevel returns the level of a paragraph, 1 to 9, or 0 if it is not a
// heading. It may be set on the paragraph or on its style and its parents.
func outlineLevel(paragraph *xmltree.Node, styles map[string]styleEntry) int {
	level := func(props *xmltree.Node) (int, bool) {
		if props == nil || childNamed(props, "outlineLvl") == nil {
			return 0, false
		}
		value := number(childNamed(props, "outlineLvl"), "val")
		if value < 0 || value > 8 { // 9 means body text
			return 0, true
		}
		return value + 1, true
	}
	props := childNamed(paragraph, "pPr")
	if props == nil {
		return 0
	}
	if found, ok := level(props); ok {
		return found
	}
	id := attribute(childNamed(props, "pStyle"), "val")
	for seen := map[string]bool{}; id != "" && !seen[id]; {
		seen[id] = true
		style, ok := styles[id]
		if !ok {
			break
		}
		if found, ok := level(childNamed(style.node, "pPr")); ok {
			return found
		}
		id = attribute(childNamed(style.node, "basedOn"), "val")
	}
	return 0
}

// headings lists the headings of the body in reading order.
func (d *Document) headings(from, to int) ([]heading, error) {
	styles, err := d.paragraphStyles()
	if err != nil {
		return nil, err
	}
	tree, err := d.core.Tree(d.mainPart)
	if err != nil {
		return nil, err
	}
	var found []heading
	var walk func(node *xmltree.Node)
	walk = func(node *xmltree.Node) {
		if node.Kind() != xmltree.ElementKind || (dialect{d}).Skip(node) ||
			(dialect{d}).Duplicate(node) || word(node) == "txbxContent" {
			return
		}
		if word(node) == "p" {
			level := outlineLevel(node, styles)
			if text := d.core.Line(node); level >= from && level <= to && text != "" {
				found = append(found, heading{node: node, level: level, text: text})
			}
			return
		}
		for _, child := range node.Children() {
			walk(child)
		}
	}
	walk(tree.Root())
	return found, nil
}

// anchor returns the bookmark of a heading used by tables of contents,
// creating it the first time.
func (b *builder) anchor(paragraph *xmltree.Node) (string, error) {
	for _, child := range paragraph.Children() {
		if word(child) == "bookmarkStart" && strings.HasPrefix(attribute(child, "name"), "_Toc") {
			return attribute(child, "name"), nil
		}
	}
	if b.doc.bookmarks == nil {
		if err := b.doc.readBookmarks(); err != nil {
			return "", err
		}
	}
	// The first number that is free. No number below the last one found became
	// free since the bookmarks were read, so the search goes on from there: a
	// document of thousands of headings would otherwise count from 1 for each.
	n := max(b.doc.tocNumber, 1)
	name := fmt.Sprintf("_Toc%09d", n)
	for b.doc.bookmarks[strings.ToLower(name)] {
		n++
		name = fmt.Sprintf("_Toc%09d", n)
	}
	b.doc.tocNumber = n
	start, end, err := b.bookmark(name)
	if err != nil {
		return "", err
	}
	if props := childNamed(paragraph, "pPr"); props != nil {
		props.InsertAfter(start)
	} else {
		paragraph.Prepend(start)
	}
	paragraph.Append(end)
	b.doc.core.Changed(b.part)
	return name, nil
}

// build writes the title and one entry per heading, replacing the earlier ones.
func (t *toc) build() {
	b, d := t.builder, t.builder.doc
	headings, err := d.headings(t.style.MinLevel, t.style.MaxLevel)
	if err != nil {
		d.core.Fail(err)
		return
	}
	for _, child := range t.content.Children() {
		child.Remove()
	}
	// The headings are in the body, wherever the table of contents is.
	main, _, err := d.builder(d.mainPart)
	if err != nil {
		d.core.Fail(err)
		return
	}

	styled := func(style string) (p, props *xmltree.Node) {
		p, props = b.el("p"), b.el("pPr")
		props.Append(b.el("pStyle", "val", style))
		p.Append(props)
		return p, props
	}
	if t.style.Title != "" {
		p, _ := styled(t.title)
		(&paragraph{builder: b, node: p}).AddText(t.style.Title)
		t.content.Append(p)
	}

	run := func(child *xmltree.Node) *xmltree.Node {
		r := b.el("r")
		r.Append(child)
		return r
	}
	// field returns the runs that open and close a field instruction.
	field := func(instruction string) (open []*xmltree.Node, end *xmltree.Node) {
		code := b.el("instrText")
		code.SetAttr("xml:space", "preserve")
		code.Append(xmltree.NewText(" " + instruction + " "))
		return []*xmltree.Node{
			run(b.el("fldChar", "fldCharType", "begin")),
			run(code),
			run(b.el("fldChar", "fldCharType", "separate")),
		}, run(b.el("fldChar", "fldCharType", "end"))
	}
	begin, end := field(fmt.Sprintf(`TOC \o "%d-%d" \h \z \u`, t.style.MinLevel, t.style.MaxLevel))

	width := d.widthAround(t.content) // the page may have changed since AddTOC
	var last *xmltree.Node
	for i, h := range headings {
		name, err := main.anchor(h.node)
		if err != nil {
			d.core.Fail(err)
			return
		}
		p, props := styled(t.levels[h.level-t.style.MinLevel])
		tabs := b.el("tabs")
		tabs.Append(b.el("tab", "val", "right", "leader", "dot", "pos", twips(width)))
		props.Append(tabs)
		if i == 0 {
			p.Append(begin...)
		}
		link := b.el("hyperlink", "anchor", name)
		(&paragraph{builder: b, node: link}).AddText(h.text)
		link.Append(run(b.el("tab")))
		open, close := field("PAGEREF " + name + ` \h`)
		link.Append(open...)
		link.Append(close)
		p.Append(link)
		t.content.Append(p)
		last = p
	}
	if last == nil { // no headings yet: an empty field
		last = b.el("p")
		last.Append(begin...)
		t.content.Append(last)
	}
	last.Append(end)
	d.core.Changed(b.part)
}
