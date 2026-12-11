package docx

// Creating paragraphs and tables. Word is strict about the order of elements,
// so every properties block below is assembled in the order of the schema.

import (
	"fmt"
	"github.com/gtcesar/lauda/internal/seal"
	"math"
	"strconv"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/document"
	"github.com/gtcesar/lauda/internal/xmltree"
)

// transitional is the namespace Word writes by default. Creating content in the
// strict variant is not supported yet.
const transitional = "http://schemas.openxmlformats.org/wordprocessingml/2006/main"

// builder creates elements for one part, using the prefix that part uses.
type builder struct {
	seal.Seal
	doc    *Document
	part   string
	prefix string // "w:" in practically every document
	// What was asked for and cannot go where it was asked, set by AddLink and
	// read by SetInline. Outside a draft it is reported when saving.
	draft   bool
	refused string
}

func (d *Document) builder(part string) (*builder, *xmltree.Node, error) {
	tree, err := d.core.Tree(part)
	if err != nil {
		return nil, nil, err
	}
	root := tree.Root()
	prefix := root.Name().Prefix
	if root.Namespace() != transitional || prefix == "" {
		return nil, nil, fmt.Errorf("%w: creating content in %s", lauda.ErrUnsupported, part)
	}
	if !d.canonical[root] {
		if d.canonical == nil {
			d.canonical = map[*xmltree.Node]bool{}
		}
		d.canonical[root] = true
		root.Canonical(map[string]string{transitional: prefix})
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
	hex, err := document.Color(value)
	if err != nil {
		b.doc.core.Fail(err)
		return "", false
	}
	return hex, true
}

func twips(l lauda.Length) string { return strconv.Itoa(inTwips(l)) }

// inTwips converts to the unit of page and table sizes, 1/1440 of an inch.
func inTwips(l lauda.Length) int { return int(math.Round(float64(l) / 635)) }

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
	before      *xmltree.Node    // blocks go before this node; nil appends at the end
	body        bool             // the body: blocks go before the last section
	place       bool             // where a mark was: nothing to list
	cell        bool             // cells, headers and footers end with a paragraph
	placeholder *xmltree.Node    // the empty paragraph a cell must not be without
	anchor      *document.Anchor // beside a block of the document
}

var _ lauda.Container = (*container)(nil)

func (c *container) add(block *xmltree.Node) {
	c.doc.core.Writing(c.parent)
	// A paragraph found by Blocks may have been written in since.
	var ending *xmltree.Node // the end of a section it was keeping
	if c.holding() {
		ending = sectionOf(c.placeholder)
		c.placeholder.Remove()
		c.doc.core.Removed(c.placeholder) // writing to it now is an error
	}
	c.placeholder = nil
	if c.anchor != nil {
		c.insert(block, ending)
		return
	}
	// Looked up every time: a new section changes which element is the last.
	// The one found before is still the one while it is there: a long document
	// is not read whole for each block added to it.
	if c.body && (c.before == nil || c.before.Parent() != c.parent) {
		c.before = childNamed(c.parent, "sectPr")
	}
	if c.before != nil {
		c.before.InsertBefore(block)
	} else {
		c.parent.Append(block)
	}
	// A cell has to end with a paragraph, so one follows a nested table.
	if c.cell && block.Name().Local != "p" {
		c.placeholder = c.el("p")
		c.parent.Append(c.placeholder)
	}
	c.doc.core.Changed(c.part)
}

// holding reports whether the placeholder is still there and empty. In a cell
// it also has to be the last element: another reference to the same cell may
// have used it or added after.
func (c *container) holding() bool {
	if c.placeholder == nil || c.placeholder.Parent() != c.parent || !onlyProperties(c.placeholder) {
		return false
	}
	// Beside a block, it was put there by this container alone.
	if c.anchor != nil {
		return true
	}
	children := c.parent.Children()
	for i := len(children) - 1; i >= 0; i-- {
		if children[i].Kind() == xmltree.ElementKind {
			return children[i] == c.placeholder
		}
	}
	return false
}

// AddParagraph appends an empty paragraph.
func (c *container) AddParagraph(style ...lauda.ParagraphStyle) lauda.Paragraph {
	// The empty paragraph of a cell takes the first text, with its formatting.
	if c.holding() {
		c.doc.core.Writing(c.parent)
		return c.claim(first(style))
	}
	p := c.el("p")
	appendIfFilled(p, c.paragraphProps(first(style)))
	c.add(p)
	return &paragraph{builder: c.builder, node: p}
}

// paragraphProps builds the w:pPr of a style, in the order of the schema.
func (b *builder) paragraphProps(s lauda.ParagraphStyle) *xmltree.Node {
	props := b.el("pPr")
	if err := document.CheckParagraph(s); err != nil {
		b.doc.core.Fail(err)
		return props
	}
	if s.Style != "" {
		if id, ok := b.styleRef(s.Style, false); ok {
			props.Append(b.el("pStyle", "val", id))
		}
	}
	if s.KeepNext {
		props.Append(b.el("keepNext"))
	}
	if s.KeepLines {
		props.Append(b.el("keepLines"))
	}
	if s.PageBreakBefore {
		props.Append(b.el("pageBreakBefore"))
	}
	if s.WidowControl {
		props.Append(b.el("widowControl"))
	}
	b.decoration(props, s)
	if len(s.Tabs) > 0 {
		props.Append(b.tabStops(s.Tabs))
	}
	// Only what was asked: a zero written here would override the named style.
	before := s.SpaceBefore != 0 || s.NoSpaceBefore
	after := s.SpaceAfter != 0 || s.NoSpaceAfter
	if before || after || s.LineSpacing != 0 {
		spacing := b.el("spacing")
		if before {
			spacing.SetAttr(b.prefix+"before", twips(s.SpaceBefore))
		}
		if after {
			spacing.SetAttr(b.prefix+"after", twips(s.SpaceAfter))
		}
		if s.LineSpacing != 0 {
			// 240 is one line.
			spacing.SetAttr(b.prefix+"line", strconv.Itoa(int(math.Round(s.LineSpacing*240))))
			spacing.SetAttr(b.prefix+"lineRule", "auto")
		}
		props.Append(spacing)
	}
	if s.IndentLeft != 0 || s.IndentRight != 0 || s.IndentFirstLine != 0 {
		indent := b.el("ind")
		if s.IndentLeft != 0 {
			indent.SetAttr(b.prefix+"left", twips(s.IndentLeft))
		}
		if s.IndentRight != 0 {
			indent.SetAttr(b.prefix+"right", twips(s.IndentRight))
		}
		if s.IndentFirstLine > 0 {
			indent.SetAttr(b.prefix+"firstLine", twips(s.IndentFirstLine))
		} else if s.IndentFirstLine < 0 {
			indent.SetAttr(b.prefix+"hanging", twips(-s.IndentFirstLine))
		}
		props.Append(indent)
	}
	if s.ContextualSpacing {
		props.Append(b.el("contextualSpacing"))
	}
	if value, ok := alignments[s.Align]; ok {
		props.Append(b.el("jc", "val", value))
	}
	return props
}

// AddText appends a paragraph with one run.
func (c *container) AddText(text string, style ...lauda.TextStyle) lauda.Paragraph {
	return c.AddParagraph().AddText(text, style...)
}

type paragraph struct {
	*builder
	node *xmltree.Node
	base *xmltree.Node // formatting of the text of the empty cell it came from
}

// run creates a w:r with the formatting, still without content.
func (p *paragraph) run(s lauda.TextStyle) *xmltree.Node {
	run := p.el("r")
	appendIfFilled(run, p.textProps(s))
	if p.base != nil {
		if err := (inliner{p.doc}).merge(p.base, run); err != nil {
			p.doc.core.Fail(err)
		}
	}
	return run
}

// textProps builds the w:rPr of a style, in the order of the schema.
// The names Word gives to the lines under text.
var underlines = map[lauda.UnderlineStyle]string{
	lauda.UnderlineDefault: "single", lauda.UnderlineSingle: "single", lauda.UnderlineDouble: "double", lauda.UnderlineThick: "thick",
	lauda.UnderlineDotted: "dotted", lauda.UnderlineDashed: "dash", lauda.UnderlineWavy: "wave",
	lauda.UnderlineWords: "words",
}

func (b *builder) textProps(s lauda.TextStyle) *xmltree.Node {
	props := b.el("rPr")
	if err := document.CheckText(s); err != nil {
		b.doc.core.Fail(err)
		return props
	}
	if s.Style != "" {
		if id, ok := b.styleRef(s.Style, true); ok {
			props.Append(b.el("rStyle", "val", id))
		}
	}
	if s.Font != "" {
		props.Append(b.el("rFonts", "ascii", s.Font, "hAnsi", s.Font, "eastAsia", s.Font, "cs", s.Font))
	}
	// The "Cs" twins apply the same to complex scripts, such as Arabic.
	if s.Bold {
		props.Append(b.el("b"))
		props.Append(b.el("bCs"))
	}
	if s.Italic {
		props.Append(b.el("i"))
		props.Append(b.el("iCs"))
	}
	if s.Caps {
		props.Append(b.el("caps"))
	}
	if s.SmallCaps {
		props.Append(b.el("smallCaps"))
	}
	if s.Strike {
		props.Append(b.el("strike"))
	}
	if s.DoubleStrike {
		props.Append(b.el("dstrike"))
	}
	if s.Hidden {
		props.Append(b.el("vanish"))
	}
	if s.Color != "" {
		if color, ok := b.color(s.Color); ok {
			props.Append(b.el("color", "val", color))
		}
	}
	if s.LetterSpacing != 0 {
		props.Append(b.el("spacing", "val", twips(s.LetterSpacing)))
	}
	if s.Size > 0 {
		half := strconv.Itoa(int(math.Round(s.Size * 2))) // sizes are in half points
		props.Append(b.el("sz", "val", half))
		props.Append(b.el("szCs", "val", half))
	}
	if s.Underline || s.UnderlineStyle != lauda.UnderlineDefault {
		props.Append(b.el("u", "val", underlines[s.UnderlineStyle]))
	}
	// Shading takes any colour; the highlighter of Word has only sixteen.
	if s.Background != "" {
		if color, ok := b.color(s.Background); ok {
			props.Append(b.el("shd", "val", "clear", "color", "auto", "fill", color))
		}
	}
	switch s.Position {
	case lauda.Superscript:
		props.Append(b.el("vertAlign", "val", "superscript"))
	case lauda.Subscript:
		props.Append(b.el("vertAlign", "val", "subscript"))
	}
	if s.Language != "" {
		code, country := document.Language(s.Language)
		if country != "" {
			code += "-" + country
		}
		props.Append(b.el("lang", "val", code))
	}
	return props
}

// AddText appends a run of text to the paragraph.
func (p *paragraph) AddText(text string, style ...lauda.TextStyle) lauda.Paragraph {
	p.doc.core.Writing(p.node)
	run := p.run(first(style))
	t := p.el("t")
	content := xmltree.NewText("")
	t.Append(content)
	run.Append(t)
	p.node.Append(run)
	// The same code that fills marks turns "\n" and "\t" into w:br and w:tab.
	dialect{p.doc}.Write(content, text)
	p.doc.core.Changed(p.part)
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
	p.doc.core.Writing(p.node)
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
	p.doc.core.Changed(p.part)
	return p
}
