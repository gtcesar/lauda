package docx

// Creating paragraphs and tables. Word is strict about the order of elements,
// so every properties block below is assembled in the order of the schema.

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/xmltree"
)

// transitional is the namespace Word writes by default. Creating content in the
// strict variant is not supported yet.
const transitional = "http://schemas.openxmlformats.org/wordprocessingml/2006/main"

// builder creates elements for one part, using the prefix that part uses.
type builder struct {
	doc    *Document
	part   string
	prefix string // "w:" in practically every document
}

func (d *Document) builder(part string) (*builder, *xmltree.Node, error) {
	tree, err := d.Tree(part)
	if err != nil {
		return nil, nil, err
	}
	root := tree.Root()
	prefix := root.Name().Prefix
	if root.Namespace() != transitional || prefix == "" {
		return nil, nil, fmt.Errorf("%w: creating content in %s", lauda.ErrUnsupported, part)
	}
	return &builder{doc: d, part: part, prefix: prefix + ":"}, root, nil
}

// el creates an element; attributes come in name, value pairs. Names are given
// without prefix: el("jc", "val", "center") becomes <w:jc w:val="center"/>.
func (b *builder) el(name string, attrs ...string) *xmltree.Node {
	node := xmltree.NewElement(b.prefix + name)
	for i := 0; i+1 < len(attrs); i += 2 {
		node.SetAttr(b.prefix+attrs[i], attrs[i+1])
	}
	return node
}

// color validates RRGGBB. A wrong value is reported when the document is saved.
func (b *builder) color(value string) (string, bool) {
	value = strings.ToUpper(strings.TrimPrefix(value, "#"))
	if _, err := strconv.ParseUint(value, 16, 32); err != nil || len(value) != 6 {
		b.doc.Fail(fmt.Errorf("%w: colour %q", lauda.ErrInvalidStyle, value))
		return "", false
	}
	return value, true
}

func twips(l lauda.Length) string { return strconv.Itoa(l.Twips()) }

// first returns the optional style argument, or the zero value.
func first[T any](values []T) T {
	var zero T
	if len(values) > 0 {
		return values[0]
	}
	return zero
}

// appendIfFilled adds a properties element only when it has something inside.
func appendIfFilled(parent, props *xmltree.Node) {
	if len(props.Children()) > 0 {
		parent.Append(props)
	}
}

var alignments = map[lauda.Align]string{
	lauda.AlignLeft: "left", lauda.AlignCenter: "center",
	lauda.AlignRight: "right", lauda.AlignJustify: "both",
}

// container is the body, a cell, or the place of a mark being replaced.
type container struct {
	*builder
	parent      *xmltree.Node
	before      *xmltree.Node // blocks go before this node; nil appends at the end
	body        bool          // the body: blocks go before the last section
	cell        bool          // cells, headers and footers end with a paragraph
	placeholder *xmltree.Node // the empty paragraph a cell must not be without
}

var _ lauda.Container = (*container)(nil)

func (c *container) add(block *xmltree.Node) {
	if c.placeholder != nil {
		c.placeholder.Remove()
		c.placeholder = nil
	}
	// Looked up every time: a new section changes which element is the last.
	if c.body {
		c.before = childNamed(c.parent, "sectPr")
	}
	if c.before != nil {
		c.before.InsertBefore(block)
	} else {
		c.parent.Append(block)
	}
	// A cell has to end with a paragraph, so one follows a nested table.
	if c.cell && block.Name().Local == "tbl" {
		c.placeholder = c.el("p")
		c.parent.Append(c.placeholder)
	}
	c.doc.Changed(c.part)
}

// AddParagraph appends an empty paragraph.
func (c *container) AddParagraph(style ...lauda.ParagraphStyle) lauda.Paragraph {
	s := first(style)
	p := c.el("p")
	props := c.el("pPr")
	if s.KeepNext {
		props.Append(c.el("keepNext"))
	}
	if s.PageBreakBefore {
		props.Append(c.el("pageBreakBefore"))
	}
	if s.SpaceBefore != 0 || s.SpaceAfter != 0 {
		props.Append(c.el("spacing", "before", twips(s.SpaceBefore), "after", twips(s.SpaceAfter)))
	}
	if s.IndentLeft != 0 {
		props.Append(c.el("ind", "left", twips(s.IndentLeft)))
	}
	if value, ok := alignments[s.Align]; ok {
		props.Append(c.el("jc", "val", value))
	}
	appendIfFilled(p, props)
	c.add(p)
	return &paragraph{builder: c.builder, node: p}
}

// AddText appends a paragraph with one run.
func (c *container) AddText(text string, style ...lauda.TextStyle) lauda.Paragraph {
	return c.AddParagraph().AddText(text, style...)
}

type paragraph struct {
	*builder
	node *xmltree.Node
}

// run creates a w:r with the formatting, still without content.
func (p *paragraph) run(s lauda.TextStyle) *xmltree.Node {
	run := p.el("r")
	props := p.el("rPr")
	if s.Font != "" {
		props.Append(p.el("rFonts", "ascii", s.Font, "hAnsi", s.Font, "cs", s.Font))
	}
	// The "Cs" twins apply the same to complex scripts, such as Arabic.
	if s.Bold {
		props.Append(p.el("b"))
		props.Append(p.el("bCs"))
	}
	if s.Italic {
		props.Append(p.el("i"))
		props.Append(p.el("iCs"))
	}
	if s.Strike {
		props.Append(p.el("strike"))
	}
	if s.Color != "" {
		if color, ok := p.color(s.Color); ok {
			props.Append(p.el("color", "val", color))
		}
	}
	if s.Size > 0 {
		half := strconv.Itoa(int(math.Round(s.Size * 2))) // sizes are in half points
		props.Append(p.el("sz", "val", half))
		props.Append(p.el("szCs", "val", half))
	}
	if s.Underline {
		props.Append(p.el("u", "val", "single"))
	}
	appendIfFilled(run, props)
	return run
}

// AddText appends a run of text to the paragraph.
func (p *paragraph) AddText(text string, style ...lauda.TextStyle) lauda.Paragraph {
	run := p.run(first(style))
	t := p.el("t")
	content := xmltree.NewText("")
	t.Append(content)
	run.Append(t)
	p.node.Append(run)
	// The same code that fills marks turns "\n" and "\t" into w:br and w:tab.
	dialect{p.doc}.Write(content, text)
	p.doc.Changed(p.part)
	return p
}

// AddPageNumber appends the number of the current page.
func (p *paragraph) AddPageNumber(style ...lauda.TextStyle) lauda.Paragraph {
	return p.field("PAGE", first(style))
}

// AddPageCount appends the number of pages of the document.
func (p *paragraph) AddPageCount(style ...lauda.TextStyle) lauda.Paragraph {
	return p.field("NUMPAGES", first(style))
}

// field writes an instruction the editor calculates. Word keeps it in a series
// of runs: begin, instruction, separator, last result and end.
func (p *paragraph) field(instruction string, s lauda.TextStyle) lauda.Paragraph {
	add := func(child *xmltree.Node) {
		run := p.run(s)
		run.Append(child)
		p.node.Append(run)
	}
	add(p.el("fldChar", "fldCharType", "begin"))
	code := p.el("instrText")
	code.SetAttr("xml:space", "preserve")
	code.Append(xmltree.NewText(" " + instruction + " "))
	add(code)
	add(p.el("fldChar", "fldCharType", "separate"))
	result := p.el("t")
	result.Append(xmltree.NewText("1")) // replaced by the editor
	add(result)
	add(p.el("fldChar", "fldCharType", "end"))
	p.doc.Changed(p.part)
	return p
}
