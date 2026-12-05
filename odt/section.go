package odt

// Pages. In OpenDocument the setup of a page is a "page layout", and a "master
// page" in styles.xml joins a layout with a header and a footer. A section
// begins at the paragraph or table whose style names a master page.

import (
	"cmp"
	"fmt"
	"github.com/gtcesar/lauda/internal/seal"
	"slices"
	"strconv"
	"strings"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/document"
	"github.com/gtcesar/lauda/internal/xmltree"
)

type section struct {
	seal.Seal
	doc    *Document
	master string // name of the master page
}

var _ lauda.Section = (*section)(nil)

// The order the schema requires inside a master page and a page layout.
var (
	masterOrder = []string{"header", "header-left", "header-first", "footer", "footer-left", "footer-first"}
	layoutOrder = []string{"page-layout-properties", "header-style", "footer-style"}
)

// inheritedMark is the comment that tells a header or footer is still the copy
// of the previous section. Being in the file, it survives saving and opening;
// editors ignore it.
const inheritedMark = "lauda:inherited"

// inheritedFrom returns the mark of a header or footer, or nil.
func inheritedFrom(node *xmltree.Node) *xmltree.Node {
	for _, child := range node.Children() {
		if child.Kind() == xmltree.CommentKind && string(child.Bytes()) == "<!--"+inheritedMark+"-->" {
			return child
		}
	}
	return nil
}

// The distance from the edge of the sheet to a header created by the library.
var defaultDistance = lauda.Cm(1)

// isBlock reports whether an element of the body is one a section can start at.
func isBlock(node *xmltree.Node) bool {
	return node.Is("text:p") || node.Is("text:h") || node.Is("table:table") ||
		node.Is("text:list") || node.Is("text:table-of-content")
}

// blocks are the elements of the body where a section can start.
func blocks(text *xmltree.Node) []*xmltree.Node {
	var found []*xmltree.Node
	for _, child := range text.Children() {
		if isBlock(child) {
			found = append(found, child)
		}
	}
	return found
}

// firstParagraph is the block itself, or the first paragraph of a list or of a
// table of contents, which is where the style of the start of a section goes.
// nil if there is none.
func firstParagraph(block *xmltree.Node) *xmltree.Node {
	if !block.Is("text:list") && !block.Is("text:table-of-content") {
		return block
	}
	var found *xmltree.Node
	block.Walk(func(node *xmltree.Node) bool {
		if found == nil && (node.Is("text:p") || node.Is("text:h")) {
			found = node
		}
		return found == nil
	})
	return found
}

// styleAttribute says which attribute of a block holds its style, and the
// family of that style.
func styleAttribute(block *xmltree.Node) (attribute, family string) {
	if block.Is("table:table") {
		return "table:style-name", "table"
	}
	return "text:style-name", "paragraph"
}

// namedChild finds the element called element whose style:name is name.
func namedChild(parent *xmltree.Node, element, name string) *xmltree.Node {
	if parent != nil && name != "" {
		for _, node := range parent.Children() {
			if value, _ := node.Attr("style:name"); node.Is(element) && value == name {
				return node
			}
		}
	}
	return nil
}

// breakOf returns the master page a paragraph or table starts, or "".
func (b *builder) breakOf(block *xmltree.Node) string {
	if block = firstParagraph(block); block == nil {
		return ""
	}
	style := b.styleOf(block)
	if style == nil {
		return ""
	}
	master, _ := style.Attr("style:master-page-name")
	return master
}

// breaksBefore reports whether the style of a paragraph asks for a new page or
// column before it.
func (b *builder) breaksBefore(block *xmltree.Node) bool {
	style := b.styleOf(block)
	if style == nil {
		return false
	}
	props := childElement(style, "style:paragraph-properties")
	if props == nil {
		return false
	}
	value, _ := props.Attr("fo:break-before")
	return value == "page" || value == "column"
}

// styleOf finds the style a block points to, or nil.
func (b *builder) styleOf(block *xmltree.Node) *xmltree.Node {
	attribute, _ := styleAttribute(block)
	name, _ := block.Attr(attribute)
	style := namedChild(childElement(b.root, "office:automatic-styles"), "style:style", name)
	if style == nil && b.doc.core.Package.Has(stylesName) {
		if tree, err := b.doc.core.Tree(stylesName); err == nil {
			style = namedChild(childElement(tree.Root(), "office:styles"), "style:style", name)
		}
	}
	return style
}

// restyle gives a block a style of its own, copied from the one it has, and
// lets change modify it.
func (b *builder) restyle(block *xmltree.Node, change func(style *xmltree.Node)) {
	attribute, family := styleAttribute(block)
	name, _ := block.Attr(attribute)
	var style *xmltree.Node
	if current := namedChild(childElement(b.root, "office:automatic-styles"), "style:style", name); current != nil {
		style = current.Clone()
	} else {
		style = b.el("style:style", "style:family", family)
		if name == "" && family == "paragraph" {
			name = b.standard()
		}
		if name != "" {
			style.SetAttr("style:parent-style-name", name)
		}
	}
	fresh := b.doc.newName(familyPrefixes[family])
	style.SetAttr("style:name", fresh)
	change(style)
	b.automatic().Append(style)
	block.SetAttr(attribute, fresh)
	b.doc.core.Changed(b.part)
}

// styleProperties returns the properties element of a block style.
func (b *builder) styleProperties(style *xmltree.Node) *xmltree.Node {
	family, _ := style.Attr("style:family")
	return b.child(style, "style:"+family+"-properties", []string{family + "-properties", "text-properties"})
}

// moveBreak passes the start of a section from one block to another.
func (b *builder) moveBreak(from, to *xmltree.Node) {
	master := b.breakOf(from)
	attribute, family := styleAttribute(from)
	name, _ := from.Attr(attribute)
	var number string
	if style := namedChild(childElement(b.root, "office:automatic-styles"), "style:style", name); style != nil {
		number, _ = childAttr(style, "style:"+family+"-properties", "style:page-number")
	}
	b.restyle(to, func(style *xmltree.Node) {
		style.SetAttr("style:master-page-name", master)
		if number != "" {
			b.styleProperties(style).SetAttr("style:page-number", number)
		}
	})
}

// dropBreak leaves a block that no longer starts a section.
func (b *builder) dropBreak(block *xmltree.Node) {
	b.restyle(block, func(style *xmltree.Node) {
		for _, properties := range style.Children() {
			properties.RemoveAttr("style:page-number")
		}
		// An empty value says no to what the parent style asks.
		parent, _ := style.Attr("style:parent-style-name")
		if b.styleMaster(parent) != "" {
			style.SetAttr("style:master-page-name", "")
		} else {
			style.RemoveAttr("style:master-page-name")
		}
	})
}

// styleMaster is the master page a named style or its parents start, or "".
func (b *builder) styleMaster(name string) string {
	if name == "" || !b.doc.core.Package.Has(stylesName) {
		return ""
	}
	tree, err := b.doc.core.Tree(stylesName)
	if err != nil {
		return ""
	}
	styles := childElement(tree.Root(), "office:styles")
	for seen := map[string]bool{}; name != "" && !seen[name]; {
		seen[name] = true
		style := namedChild(styles, "style:style", name)
		if style == nil {
			break
		}
		if master, ok := style.Attr("style:master-page-name"); ok {
			return master
		}
		name, _ = style.Attr("style:parent-style-name")
	}
	return ""
}

func childAttr(node *xmltree.Node, element, attribute string) (string, bool) {
	if child := childElement(node, element); child != nil {
		return child.Attr(attribute)
	}
	return "", false
}

// pages returns the builder of styles.xml and its master and automatic styles.
func (d *Document) pages() (b *builder, masters, automatic *xmltree.Node, err error) {
	b, err = d.builder(stylesName)
	if err != nil {
		return nil, nil, nil, err
	}
	automatic = b.automatic()
	masters = b.child(b.root, "office:master-styles", rootOrder)
	return b, masters, automatic, nil
}

// firstMaster is the master page of the first section. It only reads: a
// document without any gets "Standard" when its pages are first changed.
func (d *Document) firstMaster() (string, error) {
	content, text, err := d.officeText()
	if err != nil {
		return "", err
	}
	if all := blocks(text); len(all) > 0 {
		if master := content.breakOf(all[0]); master != "" {
			return master, nil
		}
	}
	if !d.core.Package.Has(stylesName) {
		return "Standard", nil
	}
	tree, err := d.core.Tree(stylesName)
	if err != nil {
		return "", err
	}
	masters := childElement(tree.Root(), "office:master-styles")
	if namedChild(masters, "style:master-page", "Standard") == nil && masters != nil {
		for _, node := range masters.Children() {
			if name, ok := node.Attr("style:name"); ok && node.Is("style:master-page") {
				return name, nil
			}
		}
	}
	return "Standard", nil
}

// Sections lists the sections in reading order.
func (d *Document) Sections() ([]lauda.Section, error) {
	content, text, err := d.officeText()
	if err != nil {
		return nil, err
	}
	first, err := d.firstMaster()
	if err != nil {
		return nil, err
	}
	sections := []lauda.Section{&section{doc: d, master: first}}
	for i, block := range blocks(text) {
		if master := content.breakOf(block); i > 0 && master != "" {
			sections = append(sections, &section{doc: d, master: master})
		}
	}
	return sections, nil
}

// Section returns the last section, which in most documents is the only one.
func (d *Document) Section() (lauda.Section, error) {
	all, err := d.Sections()
	if err != nil {
		return nil, err
	}
	return all[len(all)-1], nil
}

// layout returns the page layout of a master page, one that only it uses.
func (s *section) layout() (b *builder, master, layout *xmltree.Node, err error) {
	b, masters, automatic, err := s.doc.pages()
	if err != nil {
		return nil, nil, nil, err
	}
	master = namedChild(masters, "style:master-page", s.master)
	if master == nil && s.master == "Standard" && childElement(masters, "style:master-page") == nil {
		name := s.doc.newName("LLayout")
		automatic.Append(b.el("style:page-layout", "style:name", name))
		master = b.el("style:master-page", "style:name", s.master, "style:page-layout-name", name)
		masters.Append(master)
		s.doc.core.Changed(stylesName)
	}
	if master == nil {
		return nil, nil, nil, fmt.Errorf("%w: master page %q", lauda.ErrWrongFormat, s.master)
	}
	name, _ := master.Attr("style:page-layout-name")
	layout = namedChild(automatic, "style:page-layout", name)
	shared := slices.ContainsFunc(masters.Children(), func(other *xmltree.Node) bool {
		value, _ := other.Attr("style:page-layout-name")
		return other != master && value == name
	})
	if layout == nil || shared {
		fresh := s.doc.newName("LLayout")
		if layout == nil {
			layout = b.el("style:page-layout")
		} else {
			layout = layout.Clone()
		}
		layout.SetAttr("style:name", fresh)
		automatic.Append(layout)
		master.SetAttr("style:page-layout-name", fresh)
		s.doc.core.Changed(stylesName)
	}
	return b, master, layout, nil
}

// AddSection ends the current section where the document ends now and starts a
// new one, on a new page, with a copy of its pages, header and footer.
func (d *Document) AddSection(style ...lauda.PageStyle) (lauda.Section, error) {
	if err := document.CheckPage(document.First(style)); err != nil {
		return nil, err
	}
	if err := unsupported(document.First(style)); err != nil {
		return nil, err
	}
	current, err := d.Section()
	if err != nil {
		return nil, err
	}
	previous := current.(*section)
	_, master, layout, err := previous.layout()
	if err != nil {
		return nil, err
	}
	_, masters, automatic, err := d.pages()
	if err != nil {
		return nil, err
	}

	name, layoutName := d.newName("LMaster"), d.newName("LLayout")
	nextLayout := layout.Clone()
	nextLayout.SetAttr("style:name", layoutName)
	automatic.Append(nextLayout)
	next := master.Clone()
	next.SetAttr("style:name", name)
	next.SetAttr("style:page-layout-name", layoutName)
	next.RemoveAttr("style:display-name")
	next.RemoveAttr("style:next-style-name")
	// As in Word, a different first page is a choice of each section.
	for _, child := range next.Children() {
		if child.Is("style:header-first") || child.Is("style:footer-first") {
			child.Remove()
		}
	}
	masters.Append(next)
	d.core.Changed(stylesName)
	// The copied headers show until the new section asks for its own.
	for _, child := range next.Children() {
		if child.Kind() == xmltree.ElementKind && inheritedFrom(child) == nil {
			child.Prepend(xmltree.NewComment(inheritedMark))
		}
	}

	content, text, err := d.officeText()
	if err != nil {
		return nil, err
	}
	// An empty first section needs a paragraph, or the new one would take its
	// place.
	if len(blocks(text)) == 0 {
		d.pending = nil
		(&container{builder: content, parent: text, body: true}).add(content.el("text:p"))
	}
	p := content.el("text:p", "text:style-name",
		content.auto("paragraph", content.standard(), nil, "style:master-page-name", name))
	d.pending = nil
	(&container{builder: content, parent: text, body: true}).add(p)
	d.pending = p

	s := &section{doc: d, master: name}
	if len(style) > 0 {
		s.SetPage(style[0])
	}
	return s, nil
}

// parseLength reads a length of the file, such as "21cm" or "8.5in".
func parseLength(value string) lauda.Length {
	units := map[string]func(float64) lauda.Length{
		"cm": lauda.Cm, "mm": lauda.Mm, "in": lauda.Inch, "pt": lauda.Pt, "px": lauda.Px,
		"pc": func(v float64) lauda.Length { return lauda.Pt(v * 12) },
	}
	for unit, convert := range units {
		if number, ok := strings.CutSuffix(value, unit); ok {
			v, err := strconv.ParseFloat(number, 64)
			if err == nil {
				return convert(v)
			}
		}
	}
	return 0
}

// pageProperties reads and writes the measures of a page layout.
type pageProperties struct{ node *xmltree.Node }

func (p pageProperties) get(name string) lauda.Length {
	value, ok := p.node.Attr("fo:" + name)
	if !ok && strings.HasPrefix(name, "margin-") {
		value, _ = p.node.Attr("fo:margin") // one value for the four sides
	}
	return parseLength(value)
}

func (p pageProperties) set(name string, value lauda.Length) {
	// The shorthand would override the side being written.
	if all, ok := p.node.Attr("fo:margin"); ok && strings.HasPrefix(name, "margin-") {
		for _, side := range []string{"top", "right", "bottom", "left"} {
			p.node.SetAttr("fo:margin-"+side, all)
		}
		p.node.RemoveAttr("fo:margin")
	}
	p.node.SetAttr("fo:"+name, centimetres(value))
}

// reserved returns the properties of the space of a header or footer, or nil if
// the layout does not reserve it.
func reserved(layout *xmltree.Node, side string) *xmltree.Node {
	props := childElement(childElement(layout, "style:"+side+"-style"), "style:header-footer-properties")
	if props != nil {
		if _, ok := props.Attr("fo:min-height"); ok {
			return props
		}
	}
	return nil
}

// arrange splits a margin of Word into the two OpenDocument has: from the edge
// to the header, and the height of the header up to the text.
func (b *builder) arrange(layout *xmltree.Node, side string, margin, distance lauda.Length) {
	edge := map[string]string{"header": "margin-top", "footer": "margin-bottom"}[side]
	towardsText := map[string]string{"header": "fo:margin-bottom", "footer": "fo:margin-top"}[side]
	page := pageProperties{b.child(layout, "style:page-layout-properties", layoutOrder)}
	space := b.child(layout, "style:"+side+"-style", layoutOrder)
	props := b.child(space, "style:header-footer-properties", []string{"header-footer-properties"})

	height := lauda.Length(0)
	if margin > distance {
		page.set(edge, distance)
		height = margin - distance
	} else {
		page.set(edge, margin)
	}
	props.SetAttr("fo:min-height", centimetres(height))
	props.SetAttr(towardsText, "0cm")
}

// SetPage changes the pages of the section. A problem is reported on Save.
func (s *section) SetPage(style lauda.PageStyle) {
	if err := cmp.Or(document.CheckPage(style), unsupported(style)); err != nil {
		s.doc.core.Fail(err)
		return
	}
	b, master, layout, err := s.layout()
	if err != nil {
		s.doc.core.Fail(err)
		return
	}
	page := pageProperties{b.child(layout, "style:page-layout-properties", layoutOrder)}

	if style.Size != (lauda.PaperSize{}) || style.Orientation != lauda.OrientationDefault {
		width, height := page.get("page-width"), page.get("page-height")
		if width == 0 || height == 0 {
			width, height = lauda.A4.Width, lauda.A4.Height
		}
		wide := width > height
		if style.Size != (lauda.PaperSize{}) {
			width, height = style.Size.Width, style.Size.Height
			wide = width > height || (wide && width < height)
		}
		if style.Orientation != lauda.OrientationDefault {
			wide = style.Orientation == lauda.Landscape
		}
		if wide != (width > height) {
			width, height = height, width
		}
		page.set("page-width", width)
		page.set("page-height", height)
		orientation := "portrait"
		if wide {
			orientation = "landscape"
		}
		page.node.SetAttr("style:print-orientation", orientation)
	}

	if m := style.Margins; m != nil {
		page.set("margin-left", m.Left)
		page.set("margin-right", m.Right)
	}
	for _, side := range []struct {
		name, edge string
		distance   lauda.Length
		margin     func(lauda.Margins) lauda.Length
	}{
		{"header", "margin-top", style.HeaderDistance, func(m lauda.Margins) lauda.Length { return m.Top }},
		{"footer", "margin-bottom", style.FooterDistance, func(m lauda.Margins) lauda.Length { return m.Bottom }},
	} {
		if style.Margins == nil && side.distance == 0 {
			continue
		}
		space := reserved(layout, side.name)
		if childElement(master, "style:"+side.name) == nil || space == nil {
			// Without a header the margin is simply the margin.
			if style.Margins != nil {
				page.set(side.edge, side.margin(*style.Margins))
			}
			if side.distance > 0 {
				if s.doc.distances == nil {
					s.doc.distances = map[string]lauda.Length{}
				}
				s.doc.distances[s.master+"/"+side.name] = side.distance
			}
			continue
		}
		height, _ := space.Attr("fo:min-height")
		margin, distance := page.get(side.edge)+parseLength(height), page.get(side.edge)
		if style.Margins != nil {
			margin = side.margin(*style.Margins)
		}
		if side.distance > 0 {
			distance = side.distance
		}
		b.arrange(layout, side.name, margin, distance)
	}
	if format, ok := pageNumberFormats[style.NumberFormat]; ok {
		page.node.SetAttr("style:num-format", format)
	}
	if style.Columns > 0 || style.ColumnGap > 0 {
		b.setColumns(page.node, style.Columns, style.ColumnGap)
	}
	b.setPageBorders(page.node, style.Borders)
	s.doc.core.Changed(stylesName)

	if style.FirstNumber > 0 {
		s.setFirstNumber(style.FirstNumber)
	}
}

// setFirstNumber writes the number on the block that starts the section.
func (s *section) setFirstNumber(number int) {
	content, text, err := s.doc.officeText()
	if err != nil {
		s.doc.core.Fail(err)
		return
	}
	first, err := s.doc.firstMaster()
	if err != nil {
		s.doc.core.Fail(err)
		return
	}
	var start *xmltree.Node
	for i, block := range blocks(text) {
		if content.breakOf(block) == s.master || (i == 0 && s.master == first) {
			start = block
			break
		}
	}
	if start != nil {
		start = firstParagraph(start)
	}
	if start == nil {
		s.doc.core.Fail(fmt.Errorf("%w: page numbering needs a paragraph in the section; set it after the content", lauda.ErrUnsupported))
		return
	}
	content.restyle(start, func(style *xmltree.Node) {
		style.SetAttr("style:master-page-name", s.master)
		content.styleProperties(style).SetAttr("style:page-number", strconv.Itoa(number))
	})
}

// Header returns the header of the section for a kind of page.
func (s *section) Header(kind ...lauda.PageKind) (lauda.Container, error) {
	return s.story("header", document.First(kind))
}

// Footer returns the footer of the section for a kind of page.
func (s *section) Footer(kind ...lauda.PageKind) (lauda.Container, error) {
	return s.story("footer", document.First(kind))
}

func (s *section) story(side string, kind lauda.PageKind) (lauda.Container, error) {
	suffix, ok := map[lauda.PageKind]string{lauda.DefaultPages: "", lauda.FirstPage: "-first", lauda.EvenPages: "-left"}[kind]
	if !ok {
		return nil, fmt.Errorf("%w: page kind %d", lauda.ErrInvalidStyle, kind)
	}
	b, master, layout, err := s.layout()
	if err != nil {
		return nil, err
	}

	// element returns the header or footer of a name, creating it if needed.
	element := func(local string) *xmltree.Node {
		node := childElement(master, "style:"+local)
		if node == nil {
			node = b.el("style:" + local)
			node.Append(b.el("text:p"))
			document.InsertAfterAny(master, node, masterOrder[:slices.Index(masterOrder, local)+1])
			s.doc.core.Changed(stylesName)
		}
		return node
	}
	// The others only exist together with the ordinary one, which needs room.
	isNew := childElement(master, "style:"+side) == nil
	element(side)
	if isNew && reserved(layout, side) == nil {
		edge := map[string]string{"header": "margin-top", "footer": "margin-bottom"}[side]
		page := pageProperties{b.child(layout, "style:page-layout-properties", layoutOrder)}
		distance := s.doc.distances[s.master+"/"+side]
		if distance == 0 {
			distance = defaultDistance
		}
		b.arrange(layout, side, page.get(edge), distance)
	}
	node := element(side + suffix)

	if inheritedFrom(node) != nil {
		for _, child := range node.Children() {
			child.Remove()
		}
		node.Append(b.el("text:p"))
		s.doc.core.Changed(stylesName)
	}
	content := &container{builder: b, parent: node}
	// A single bare paragraph only holds the place.
	var elements []*xmltree.Node
	for _, child := range node.Children() {
		if child.Kind() == xmltree.ElementKind {
			elements = append(elements, child)
		}
	}
	if len(elements) == 1 && elements[0].Is("text:p") && len(elements[0].Children()) == 0 && len(elements[0].Attrs()) == 0 {
		content.placeholder = elements[0]
	}
	return content, nil
}

// textWidth is the page width without the side margins, of the last section.
func (d *Document) textWidth() lauda.Length {
	current, err := d.Section()
	if err != nil {
		return lauda.Cm(16)
	}
	return current.(*section).textWidth()
}

// widthAround is the text width of the section a node of the body is in. A node
// elsewhere, as in a header, gets the width of the last section.
func (d *Document) widthAround(node *xmltree.Node) lauda.Length {
	content, text, err := d.officeText()
	if err != nil {
		return d.textWidth()
	}
	for node.Parent() != nil && node.Parent() != text {
		node = node.Parent()
	}
	master, err := d.firstMaster()
	if node.Parent() != text || err != nil {
		return d.textWidth()
	}
	for _, child := range text.Children() {
		if isBlock(child) {
			if found := content.breakOf(child); found != "" {
				master = found
			}
		}
		if child == node {
			break
		}
	}
	return (&section{doc: d, master: master}).columnWidth()
}

func (s *section) textWidth() lauda.Length {
	fallback := lauda.Cm(16)
	_, _, layout, err := s.layout()
	if err != nil {
		return fallback
	}
	node := childElement(layout, "style:page-layout-properties")
	if node == nil {
		return fallback
	}
	page := pageProperties{node}
	if width := page.get("page-width") - page.get("margin-left") - page.get("margin-right"); width > 0 {
		return width
	}
	return fallback
}

// lastColumnWidth is the width of one column of the last section, where new
// content goes.
func (d *Document) lastColumnWidth() lauda.Length {
	current, err := d.Section()
	if err != nil {
		return d.textWidth()
	}
	return current.(*section).columnWidth()
}

// columnWidth is the width of one column of the section.
func (s *section) columnWidth() lauda.Length {
	width := s.textWidth()
	_, _, layout, err := s.layout()
	if err != nil {
		return width
	}
	columns := childElement(childElement(layout, "style:page-layout-properties"), "style:columns")
	if columns == nil {
		return width
	}
	value, _ := columns.Attr("fo:column-count")
	if count, _ := strconv.Atoi(value); count > 1 {
		gap, _ := columns.Attr("fo:column-gap")
		if narrow := (width - parseLength(gap)*lauda.Length(count-1)) / lauda.Length(count); narrow > 0 {
			return narrow
		}
	}
	return width
}

var pageNumberFormats = map[lauda.NumberFormat]string{
	lauda.FormatDecimal: "1", lauda.FormatLowerRoman: "i", lauda.FormatUpperRoman: "I",
	lauda.FormatLowerLetter: "a", lauda.FormatUpperLetter: "A",
}

// unsupported refuses what the pages of a .odt cannot do.
func unsupported(style lauda.PageStyle) error {
	switch {
	case style.Continuous:
		return fmt.Errorf("%w: a section of a .odt starts a new page", lauda.ErrUnsupported)
	case style.VAlign > lauda.VAlignTop:
		return fmt.Errorf("%w: vertical alignment of a page in a .odt", lauda.ErrUnsupported)
	}
	return nil
}

// setColumns changes the number of columns, the space between them, or both, in
// the properties of a page layout.
func (b *builder) setColumns(props *xmltree.Node, count int, gap lauda.Length) {
	columns := childElement(props, "style:columns")
	if columns != nil && gap == 0 {
		if value, ok := columns.Attr("fo:column-gap"); ok {
			gap = parseLength(value)
		}
	}
	if count == 0 {
		if columns != nil {
			columns.SetAttr("fo:column-gap", centimetres(gap))
			return
		}
		if gap > 0 { // keeps the space for when there are columns
			columns = b.el("style:columns", "fo:column-count", "1", "fo:column-gap", centimetres(gap))
			document.InsertAfterAny(props, columns, []string{"background-image"})
		}
		return
	}
	if columns != nil {
		columns.Remove()
	}
	if count == 1 {
		return
	}
	if gap == 0 {
		gap = document.DefaultColumnGap
	}
	columns = b.el("style:columns", "fo:column-count", strconv.Itoa(count), "fo:column-gap", centimetres(gap))
	document.InsertAfterAny(props, columns, []string{"background-image"})
}

// setPageBorders draws the sides that were asked, 4 points away from the text.
func (b *builder) setPageBorders(props *xmltree.Node, borders lauda.Borders) {
	changes := b.el("style:page-layout-properties")
	for i, border := range []lauda.Border{borders.Top, borders.Left, borders.Bottom, borders.Right} {
		value := borderValue(border)
		if value == "" {
			continue
		}
		changes.SetAttr("fo:border-"+sides[i], value)
		if !border.None {
			changes.SetAttr("fo:padding-"+sides[i], centimetres(lauda.Pt(4)))
		}
	}
	if len(changes.Attrs()) > 0 {
		mergeProperties(props, changes)
	}
}
