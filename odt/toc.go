package odt

// The table of contents is an index: the rules it was built with and, apart,
// the entries as they show. The entries are written when the document is
// saved, one per heading, linking to a bookmark placed on it.

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/document"
	"github.com/gtcesar/lauda/internal/xmltree"
)

type toc struct {
	builder *builder
	body    *xmltree.Node // the text:index-body
	name    string
	style   lauda.TOCStyle
	title   string   // name of the style of the title
	levels  []string // name of the entry style of each level, from MinLevel
	link    string   // name of the style of the links of the entries
}

// AddTOC appends a table of contents.
func (c *container) AddTOC(style ...lauda.TOCStyle) {
	d := c.doc
	s, err := document.Levels(document.First(style))
	if err != nil {
		d.core.Fail(err)
		return
	}
	t := &toc{builder: c.builder, style: s, name: d.newName("LToc")}
	if s.Title != "" {
		t.title, err = d.ensureStyle(lauda.NamedStyle{
			Name:      "Contents Heading",
			Paragraph: lauda.ParagraphStyle{KeepNext: true, SpaceAfter: lauda.Pt(6)},
			Text:      lauda.TextStyle{Bold: true, Size: 14},
		})
	}
	// An entry is a link, the heading, a dotted tab and the page. The editor
	// follows this template when it updates the index.
	source := c.el("text:table-of-content-source", "text:outline-level", strconv.Itoa(s.MaxLevel))
	if s.Title != "" {
		template := c.el("text:index-title-template", "text:style-name", t.title)
		// The template holds plain text only: no elements for spaces or tabs.
		template.Append(xmltree.NewText(strings.Join(strings.Fields(s.Title), " ")))
		source.Append(template)
	}
	// Without a style of their own the links of the entries would be drawn as
	// web links.
	if err == nil {
		t.link, err = d.ensureStyle(lauda.NamedStyle{Name: "Index Link", Character: true})
	}
	width := d.textWidth()
	for level := 1; level <= s.MaxLevel && err == nil; level++ {
		indent := lauda.Pt(float64(11 * (level - s.MinLevel)))
		var name string
		name, err = d.ensureStyle(lauda.NamedStyle{
			Name: "Contents " + strconv.Itoa(level),
			Paragraph: lauda.ParagraphStyle{
				IndentLeft: max(indent, 0), SpaceAfter: lauda.Pt(4),
			},
		})
		if err != nil {
			break
		}
		template := c.el("text:table-of-content-entry-template",
			"text:outline-level", strconv.Itoa(level), "text:style-name", name)
		template.Append(
			c.el("text:index-entry-link-start"),
			c.el("text:index-entry-text"),
			c.el("text:index-entry-tab-stop", "style:type", "right", "style:leader-char", "."),
			c.el("text:index-entry-page-number"),
			c.el("text:index-entry-link-end"),
		)
		source.Append(template)
		if level < s.MinLevel {
			continue
		}
		// The tab to the page number is counted from the indent.
		stops, stop := c.el("style:tab-stops"), c.el("style:tab-stop",
			"style:position", centimetres(width-max(indent, 0)), "style:type", "right",
			"style:leader-style", "dotted", "style:leader-text", ".")
		stops.Append(stop)
		props := c.el("style:paragraph-properties")
		props.Append(stops)
		t.levels = append(t.levels, c.auto("paragraph", name, []*xmltree.Node{props}))
	}
	if err != nil {
		d.core.Fail(err)
		return
	}

	index := c.el("text:table-of-content", "text:name", t.name, "text:protected", "true")
	t.body = c.el("text:index-body")
	index.Append(source, t.body)
	c.add(index)
	d.core.BeforeSave(t.build)
}

type heading struct {
	node  *xmltree.Node
	level int
	text  string
}

// headings lists the headings of the body in reading order.
func (d *Document) headings(from, to int) ([]heading, error) {
	tree, err := d.core.Tree(contentName)
	if err != nil {
		return nil, err
	}
	var found []heading
	// Text kept out of the flow does not take part in the index.
	outside := []string{"tracked-changes", "note", "table-of-content"}
	tree.Root().Walk(func(node *xmltree.Node) bool {
		if slices.Contains(outside, textName(node)) || node.Is("draw:frame") {
			return false
		}
		if textName(node) != "h" {
			return true
		}
		value, _ := node.Attr(node.Name().Prefix + ":outline-level")
		level, err := strconv.Atoi(value)
		if err != nil {
			level = 1
		}
		if text := d.core.Line(node); level >= from && level <= to && text != "" {
			found = append(found, heading{node: node, level: level, text: text})
		}
		return false
	})
	return found, nil
}

// anchor returns the bookmark of a heading used by tables of contents,
// creating it the first time.
func (b *builder) anchor(heading *xmltree.Node) (string, error) {
	for _, child := range heading.Children() {
		if textName(child) == "bookmark" {
			if name, _ := child.Attr("text:name"); strings.HasPrefix(name, "_Toc") {
				return name, nil
			}
		}
	}
	if b.doc.bookmarks == nil {
		if err := b.doc.readBookmarks(); err != nil {
			return "", err
		}
	}
	name := ""
	for n := 1; name == "" || b.doc.bookmarks[name]; n++ {
		name = fmt.Sprintf("_Toc%09d", n)
	}
	b.doc.bookmarks[name] = true
	heading.Prepend(b.el("text:bookmark", "text:name", name))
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
	for _, child := range t.body.Children() {
		child.Remove()
	}
	// The headings are in the body, wherever the table of contents is.
	main, err := d.builder(contentName)
	if err != nil {
		d.core.Fail(err)
		return
	}
	if t.style.Title != "" {
		title := b.el("text:index-title", "text:name", t.name+"_Head")
		p := b.el("text:p", "text:style-name", t.title)
		title.Append(p)
		t.body.Append(title)
		(&paragraph{builder: b, node: p}).AddText(t.style.Title)
	}
	for _, h := range headings {
		name, err := main.anchor(h.node)
		if err != nil {
			d.core.Fail(err)
			return
		}
		p := b.el("text:p", "text:style-name", t.levels[h.level-t.style.MinLevel])
		link := b.el("text:a", "xlink:type", "simple", "xlink:href", "#"+name,
			"text:style-name", t.link, "text:visited-style-name", t.link)
		p.Append(link)
		t.body.Append(p)
		(&paragraph{builder: b, node: link}).AddText(h.text)
		// The page is a reference the editor works out when it lays out.
		link.Append(b.el("text:tab"),
			b.el("text:bookmark-ref", "text:ref-name", name, "text:reference-format", "page"))
	}
	d.core.Changed(b.part)
}
