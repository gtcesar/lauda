package odt

// Creating paragraphs and text. In OpenDocument no formatting is written next
// to the text: every combination becomes an "automatic style", a style without
// a visible name, and the content points to it.

import (
	"bytes"
	"fmt"
	"github.com/gtcesar/lauda/internal/seal"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/document"
	"github.com/gtcesar/lauda/internal/xmltree"
)

const (
	contentName = contentPart
	stylesName  = "styles.xml"
)

// The namespaces creation needs, under the prefixes every producer uses.
var namespaces = []struct{ prefix, uri string }{
	{"office", "urn:oasis:names:tc:opendocument:xmlns:office:1.0"},
	{"style", "urn:oasis:names:tc:opendocument:xmlns:style:1.0"},
	{"text", textNamespace},
	{"table", "urn:oasis:names:tc:opendocument:xmlns:table:1.0"},
	{"draw", "urn:oasis:names:tc:opendocument:xmlns:drawing:1.0"},
	{"fo", "urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0"},
	{"svg", "urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0"},
	{"xlink", "http://www.w3.org/1999/xlink"},
	{"dc", "http://purl.org/dc/elements/1.1/"},
}

// The order of the sections of content.xml and styles.xml.
var rootOrder = []string{"scripts", "font-face-decls", "styles", "automatic-styles", "master-styles", "body"}

// builder creates elements for one part. Headers live in styles.xml and have
// automatic styles of their own, apart from the ones of the body.
type builder struct {
	seal.Seal
	doc  *Document
	part string
	root *xmltree.Node
	// What was asked for and cannot go where it was asked, set by AddLink.
	refused string
}

func (d *Document) builder(part string) (*builder, error) {
	if part == stylesName && !d.core.Package.Has(stylesName) {
		empty := `<?xml version="1.0" encoding="UTF-8"?>` + "\n" +
			`<office:document-styles xmlns:office="` + namespaces[0].uri + `" office:version="1.4"></office:document-styles>`
		if err := d.core.Package.Set(stylesName, []byte(empty)); err != nil {
			return nil, err
		}
		if err := d.core.Package.AddManifestEntry(stylesName, "text/xml"); err != nil {
			return nil, err
		}
	}
	tree, err := d.core.Tree(part)
	if err != nil {
		return nil, err
	}
	root := tree.Root()
	for _, ns := range namespaces {
		value, declared := root.Attr("xmlns:" + ns.prefix)
		switch {
		case !declared:
			// Written only if something else changes the part: reading with a
			// builder does not touch the file.
			root.SetAttr("xmlns:"+ns.prefix, ns.uri)
		case value != ns.uri:
			return nil, fmt.Errorf("%w: prefix %q in %s", lauda.ErrUnsupported, ns.prefix, part)
		}
	}
	// Another prefix for a namespace the library writes would hide from it what
	// is already there.
	if !d.canonical[root] {
		if d.canonical == nil {
			d.canonical = map[*xmltree.Node]bool{}
		}
		d.canonical[root] = true
		wanted := map[string]string{}
		for _, ns := range namespaces {
			wanted[ns.uri] = ns.prefix
		}
		root.Canonical(wanted)
	}
	return &builder{doc: d, part: part, root: root}, nil
}

// el creates an element; names carry their prefix and attributes come in pairs.
func (b *builder) el(name string, attrs ...string) *xmltree.Node {
	node := xmltree.NewElement(name)
	for i := 0; i+1 < len(attrs); i += 2 {
		node.SetAttr(attrs[i], attrs[i+1])
	}
	return node
}

// childElement finds a direct child by its qualified name, such as "style:style".
func childElement(node *xmltree.Node, name string) *xmltree.Node {
	if node != nil {
		for _, child := range node.Children() {
			if child.Is(name) {
				return child
			}
		}
	}
	return nil
}

// child finds or creates a child, placing it according to order.
func (b *builder) child(parent *xmltree.Node, name string, order []string) *xmltree.Node {
	if node := childElement(parent, name); node != nil {
		return node
	}
	node := b.el(name)
	local := xmltree.ParseName(name).Local
	document.InsertAfterAny(parent, node, order[:slices.Index(order, local)+1])
	b.doc.core.Changed(b.part)
	return node
}

func (b *builder) automatic() *xmltree.Node {
	return b.child(b.root, "office:automatic-styles", rootOrder)
}

// newName returns a name no style or object of the document uses.
func (d *Document) newName(prefix string) string {
	if d.names == nil {
		d.names = map[string]bool{}
		for _, part := range []string{contentName, stylesName} {
			tree, err := d.core.Tree(part)
			if err != nil {
				continue
			}
			tree.Root().Walk(func(node *xmltree.Node) bool {
				for _, a := range node.Attrs() {
					if a.Name.Local == "name" || a.Name.String() == "xml:id" {
						d.names[a.Value] = true
					}
				}
				return true
			})
		}
	}
	// Names are never given back, so the search goes on from the last one.
	if d.lastName == nil {
		d.lastName = map[string]int{}
	}
	for {
		d.lastName[prefix]++
		name := prefix + strconv.Itoa(d.lastName[prefix])
		if !d.names[name] {
			d.names[name] = true
			return name
		}
	}
}

// The prefix of the automatic style names of each family.
var familyPrefixes = map[string]string{
	"paragraph": "LP", "text": "LT", "table": "LTab", "table-column": "LCol",
	"table-row": "LRow", "table-cell": "LCell", "graphic": "LG",
}

// auto returns an automatic style with these properties, writing it only once.
// parent may be empty and attrs are attributes of the style itself.
func (b *builder) auto(family, parent string, properties []*xmltree.Node, attrs ...string) string {
	style := b.el("style:style", "style:family", family)
	if parent != "" {
		style.SetAttr("style:parent-style-name", parent)
	}
	for i := 0; i+1 < len(attrs); i += 2 {
		style.SetAttr(attrs[i], attrs[i+1])
	}
	for _, p := range properties {
		if p != nil && len(p.Attrs())+len(p.Children()) > 0 {
			style.Append(p)
		}
	}
	key := b.part + "\x00" + string(bytes.Clone(style.Bytes()))
	if name := b.doc.styles[key]; name != "" {
		return name
	}
	name := b.doc.newName(familyPrefixes[family])
	style.SetAttr("style:name", name)
	b.automatic().Append(style)
	b.doc.core.Changed(b.part)
	if b.doc.styles == nil {
		b.doc.styles = map[string]string{}
	}
	b.doc.styles[key] = name
	return name
}

// centimetres writes a length as OpenDocument expects it.
func centimetres(l lauda.Length) string {
	text := strconv.FormatFloat(float64(l)/float64(lauda.Cm(1)), 'f', 4, 64)
	return strings.TrimSuffix(strings.TrimRight(text, "0"), ".") + "cm"
}

// color validates RRGGBB. A wrong value is reported when the document is saved.
func (b *builder) color(value string) (string, bool) {
	hex, err := document.Color(value)
	if err != nil {
		b.doc.core.Fail(err)
		return "", false
	}
	return "#" + hex, true
}

var alignments = map[lauda.Align]string{
	lauda.AlignLeft: "start", lauda.AlignCenter: "center",
	lauda.AlignRight: "end", lauda.AlignJustify: "justify",
}

// paragraphProps builds the properties of a style. indent is the left indent
// already in effect, which the tab stops are counted from.
func (b *builder) paragraphProps(s lauda.ParagraphStyle, indent lauda.Length) *xmltree.Node {
	props := b.el("style:paragraph-properties")
	if err := document.CheckParagraph(s); err != nil {
		b.doc.core.Fail(err)
		return props
	}
	if value, ok := alignments[s.Align]; ok {
		props.SetAttr("fo:text-align", value)
	}
	if s.SpaceBefore != 0 || s.NoSpaceBefore {
		props.SetAttr("fo:margin-top", centimetres(s.SpaceBefore))
	}
	if s.SpaceAfter != 0 || s.NoSpaceAfter {
		props.SetAttr("fo:margin-bottom", centimetres(s.SpaceAfter))
	}
	if s.IndentLeft != 0 {
		props.SetAttr("fo:margin-left", centimetres(s.IndentLeft))
		indent = s.IndentLeft
	}
	if s.IndentRight != 0 {
		props.SetAttr("fo:margin-right", centimetres(s.IndentRight))
	}
	if s.IndentFirstLine != 0 {
		props.SetAttr("fo:text-indent", centimetres(s.IndentFirstLine))
	}
	if s.LineSpacing != 0 {
		props.SetAttr("fo:line-height", strconv.Itoa(int(math.Round(s.LineSpacing*100)))+"%")
	}
	b.decoration(props, s)
	if len(s.Tabs) > 0 {
		props.Append(b.tabStops(s.Tabs, indent))
	}
	if s.KeepNext {
		props.SetAttr("fo:keep-with-next", "always")
	}
	if s.PageBreakBefore {
		props.SetAttr("fo:break-before", "page")
	}
	if s.KeepLines {
		props.SetAttr("fo:keep-together", "always")
	}
	if s.WidowControl {
		props.SetAttr("fo:widows", "2")
		props.SetAttr("fo:orphans", "2")
	}
	if s.ContextualSpacing {
		props.SetAttr("style:contextual-spacing", "true")
	}
	return props
}

func (b *builder) textProps(s lauda.TextStyle) *xmltree.Node {
	props := b.el("style:text-properties")
	if err := document.CheckText(s); err != nil {
		b.doc.core.Fail(err)
		return props
	}
	// Western, Asian and complex scripts have separate attributes.
	all := func(name, value string) {
		props.SetAttr("fo:"+name, value)
		props.SetAttr("style:"+name+"-asian", value)
		props.SetAttr("style:"+name+"-complex", value)
	}
	if s.Font != "" {
		family := s.Font
		if strings.Contains(family, " ") {
			family = "'" + family + "'"
		}
		props.SetAttr("fo:font-family", family)
		props.SetAttr("style:font-family-asian", family)
		props.SetAttr("style:font-family-complex", family)
	}
	if s.Size > 0 {
		all("font-size", strconv.FormatFloat(s.Size, 'f', -1, 64)+"pt")
	}
	if s.Bold {
		all("font-weight", "bold")
	}
	if s.Italic {
		all("font-style", "italic")
	}
	if s.Underline || s.UnderlineStyle != lauda.UnderlineDefault {
		// The kind and the mode are said even when usual, so that they replace
		// the ones of the text around.
		line, width := "solid", "auto"
		props.SetAttr("style:text-underline-type", "single")
		props.SetAttr("style:text-underline-mode", "continuous")
		switch s.UnderlineStyle {
		case lauda.UnderlineDouble:
			props.SetAttr("style:text-underline-type", "double")
		case lauda.UnderlineThick:
			width = "bold"
		case lauda.UnderlineDotted:
			line = "dotted"
		case lauda.UnderlineDashed:
			line = "dash"
		case lauda.UnderlineWavy:
			line = "wave"
		case lauda.UnderlineWords:
			props.SetAttr("style:text-underline-mode", "skip-white-space")
		}
		props.SetAttr("style:text-underline-style", line)
		props.SetAttr("style:text-underline-width", width)
		props.SetAttr("style:text-underline-color", "font-color")
	}
	if s.Strike || s.DoubleStrike {
		props.SetAttr("style:text-line-through-style", "solid")
		props.SetAttr("style:text-line-through-type", "single")
	}
	if s.DoubleStrike {
		props.SetAttr("style:text-line-through-type", "double")
	}
	if s.LetterSpacing != 0 {
		props.SetAttr("fo:letter-spacing", centimetres(s.LetterSpacing))
	}
	if s.Hidden {
		props.SetAttr("text:display", "none")
	}
	if s.Language != "" {
		code, country := document.Language(s.Language)
		// A region written in digits, as in "es-419", goes where a country does:
		// LibreOffice reads it there, and loses it if it comes in
		// style:rfc-language-tag, the way it writes one itself.
		if country == "" {
			country = "none"
		}
		props.SetAttr("fo:language", code)
		props.SetAttr("fo:country", country)
	}
	if s.Color != "" {
		if color, ok := b.color(s.Color); ok {
			props.SetAttr("fo:color", color)
		}
	}
	if s.Background != "" {
		if color, ok := b.color(s.Background); ok {
			props.SetAttr("fo:background-color", color)
		}
	}
	// Raised or lowered, at the size editors use by default.
	switch s.Position {
	case lauda.Superscript:
		props.SetAttr("style:text-position", "super 58%")
	case lauda.Subscript:
		props.SetAttr("style:text-position", "sub 58%")
	}
	// LibreOffice keeps both as one setting: writing the other one as "none"
	// would undo this one.
	if s.Caps {
		props.SetAttr("fo:text-transform", "uppercase")
	}
	if s.SmallCaps {
		props.SetAttr("fo:font-variant", "small-caps")
	}
	return props
}

// standard is the base paragraph style, when the document has one.
func (b *builder) standard() string {
	if s, err := b.doc.findStyle("Standard", false); err == nil && s != nil {
		return s.ID
	}
	return ""
}

// paragraphElement creates a text:p, or a text:h for a heading style.
func (b *builder) paragraphElement(s lauda.ParagraphStyle, level int) *xmltree.Node {
	parent := ""
	if s.Style != "" {
		if found := b.mustStyle(s.Style, false); found != nil {
			parent = found.ID
			if level == 0 {
				level = found.level
			}
		}
	}
	name := parent
	base := parent
	if base == "" {
		base = b.standard()
	}
	if props := b.paragraphProps(s, b.indentOf(base)); filled(props) {
		name = b.auto("paragraph", base, []*xmltree.Node{props})
	}
	p := b.el("text:p")
	if level > 0 {
		p = b.el("text:h", "text:outline-level", strconv.Itoa(level))
	}
	if name != "" {
		p.SetAttr("text:style-name", name)
	}
	return p
}

// textStyleName returns the style of a run, or "" when it needs none.
func (b *builder) textStyleName(s lauda.TextStyle) string {
	parent := ""
	if s.Style != "" {
		if found := b.mustStyle(s.Style, true); found != nil {
			parent = found.ID
		}
	}
	if props := b.textProps(s); len(props.Attrs()) > 0 {
		return b.auto("text", parent, []*xmltree.Node{props})
	}
	return parent
}

// container is the body, a cell, a header or the place of a mark.
type container struct {
	*builder
	parent      *xmltree.Node
	before      *xmltree.Node // blocks go before this node; nil appends at the end
	body        bool
	place       bool             // where a mark was: nothing to list
	placeholder *xmltree.Node    // empty paragraph removed by the first block
	anchor      *document.Anchor // beside a block of the document
}

var _ lauda.Container = (*container)(nil)

// What the schema keeps after the content of the body.
var epilogue = []string{"named-expressions", "database-ranges", "data-pilot-tables", "consolidation", "dde-links"}

// end is the node new blocks go before, or nil.
func (c *container) end() *xmltree.Node {
	if !c.body {
		return c.before
	}
	// From the end, where they are: a long document is not read whole for each
	// block added to it.
	var first *xmltree.Node
	for child := range c.parent.Backward() {
		if child.Kind() != xmltree.ElementKind {
			continue
		}
		if child.Name().Prefix != "table" || !slices.Contains(epilogue, child.Name().Local) {
			break
		}
		first = child
	}
	return first
}

// last is the element a new block would follow.
func (c *container) last() *xmltree.Node {
	if c.anchor != nil {
		switch {
		case c.anchor.Node.Parent() == nil:
			return nil
		case c.anchor.After:
			return c.anchor.Node
		}
		return previousElement(c.anchor.Node)
	}
	end := c.end()
	passed := end == nil
	for child := range c.parent.Backward() {
		switch {
		case !passed:
			passed = child == end
		case child.Kind() == xmltree.ElementKind:
			return child
		}
	}
	return nil
}

func (c *container) add(block *xmltree.Node) {
	c.doc.core.Writing(c.parent)
	// A paragraph found by Blocks may have been written in since.
	if c.holding() {
		c.placeholder.Remove()
		c.doc.core.Removed(c.placeholder) // writing to it now is an error
	}
	c.placeholder = nil
	// A comment holds only paragraphs and lists.
	if inComment(c.parent) {
		switch {
		case block.Is("text:h"):
			block.RemoveAttr("text:outline-level")
			block.Rename("text:p")
		case !block.Is("text:p") && !block.Is("text:list"):
			c.doc.core.Fail(fmt.Errorf("%w: only paragraphs and lists go in a comment", lauda.ErrUnsupported))
			return
		}
	}
	if c.anchor != nil {
		c.insert(block)
		return
	}
	// The first block of a new section takes the place of the empty paragraph
	// that was holding its page break.
	pending := c.doc.pending
	var target *xmltree.Node // where the page break goes
	if isBlock(block) {
		target = firstParagraph(block)
	}
	takes := c.body && pending != nil && c.last() == pending && len(pending.Children()) == 0 && target != nil
	if end := c.end(); end != nil {
		end.InsertBefore(block)
	} else {
		c.parent.Append(block)
	}
	if takes {
		c.moveBreak(pending, target)
		pending.Remove()
		c.doc.pending = nil
	}
	c.doc.core.Changed(c.part)
}

// holding reports whether the placeholder is still there, empty and the last
// element. Another reference to the same cell may have used it or added after.
func (c *container) holding() bool {
	if c.placeholder == nil || c.placeholder.Parent() != c.parent || !emptyParagraph(c.placeholder) {
		return false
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
		return c.claim(document.First(style))
	}
	p := c.paragraphElement(document.First(style), 0)
	c.add(p)
	return &paragraph{builder: c.builder, node: p}
}

// AddText appends a paragraph with one run.
func (c *container) AddText(text string, style ...lauda.TextStyle) lauda.Paragraph {
	return c.AddParagraph().AddText(text, style...)
}

// AddImage appends a paragraph with one image.
func (c *container) AddImage(data []byte, style ...lauda.ImageStyle) lauda.Paragraph {
	return c.AddParagraph().AddImage(data, style...)
}

type paragraph struct {
	*builder
	node  *xmltree.Node
	spans []string // formatting of the text of the empty cell it came from
}

// target is where a run goes: the paragraph itself, or a span with its style.
func (p *paragraph) target(s lauda.TextStyle) *xmltree.Node {
	target := p.node
	names := p.spans
	if name := p.textStyleName(s); name != "" {
		names = append(slices.Clone(names), name)
	}
	for _, name := range names {
		span := p.el("text:span", "text:style-name", name)
		target.Append(span)
		target = span
	}
	return target
}

// AddText appends a run of text to the paragraph.
func (p *paragraph) AddText(text string, style ...lauda.TextStyle) lauda.Paragraph {
	p.doc.core.Writing(p.node)
	content := xmltree.NewText("")
	p.target(document.First(style)).Append(content)
	// The same code that fills marks writes line breaks, tabs and spaces.
	dialect{p.doc}.Write(content, text)
	p.doc.core.Changed(p.part)
	return p
}

// AddPageNumber appends the number of the current page.
func (p *paragraph) AddPageNumber(style ...lauda.TextStyle) lauda.Paragraph {
	return p.field(p.el("text:page-number", "text:select-page", "current"), document.First(style))
}

// AddPageCount appends the number of pages of the document.
func (p *paragraph) AddPageCount(style ...lauda.TextStyle) lauda.Paragraph {
	return p.field(p.el("text:page-count"), document.First(style))
}

func (p *paragraph) field(field *xmltree.Node, s lauda.TextStyle) lauda.Paragraph {
	p.doc.core.Writing(p.node)
	field.Append(xmltree.NewText("1")) // replaced by the editor
	p.target(s).Append(field)
	p.doc.core.Changed(p.part)
	return p
}
