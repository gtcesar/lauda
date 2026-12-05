package docx

// Sections. Word describes a section in a w:sectPr placed at its end: the one
// of the last section is the last element of the body, the others live inside
// the paragraph that closes them.

import (
	"fmt"
	"github.com/gtcesar/lauda/internal/seal"
	"slices"
	"strconv"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/document"
	"github.com/gtcesar/lauda/internal/xmltree"
)

type section struct {
	seal.Seal
	doc  *Document
	node *xmltree.Node // the w:sectPr
}

var _ lauda.Section = (*section)(nil)

// The order the schema requires inside w:sectPr.
var sectionOrder = []string{
	"headerReference", "footerReference", "footnotePr", "endnotePr", "type", "pgSz", "pgMar",
	"paperSrc", "pgBorders", "lnNumType", "pgNumType", "cols", "formProt", "vAlign",
	"noEndnote", "titlePg", "textDirection", "bidi", "rtlGutter", "docGrid", "printerSettings",
}

// property returns the child of the w:sectPr, creating it in its place.
func (s *section) property(b *builder, name string) *xmltree.Node {
	if node := childNamed(s.node, name); node != nil {
		return node
	}
	node := b.el(name)
	document.InsertAfterAny(s.node, node, sectionOrder[:slices.Index(sectionOrder, name)+1])
	return node
}

// mainBody returns the builder of the main part, the body and the w:sectPr of
// the last section, creating it if the document has none.
func (d *Document) mainBody() (*builder, *xmltree.Node, *xmltree.Node, error) {
	b, root, err := d.builder(d.mainPart)
	if err != nil {
		return nil, nil, nil, err
	}
	body := childNamed(root, "body")
	if body == nil {
		return nil, nil, nil, fmt.Errorf("%w: document has no body", lauda.ErrWrongFormat)
	}
	last := childNamed(body, "sectPr")
	if last == nil {
		// Written only if something else changes the body: asking for the
		// sections does not touch the file.
		last = b.el("sectPr")
		body.Append(last)
	}
	return b, body, last, nil
}

// Section returns the last section, which in most documents is the only one.
func (d *Document) Section() (lauda.Section, error) {
	_, _, last, err := d.mainBody()
	if err != nil {
		return nil, err
	}
	return &section{doc: d, node: last}, nil
}

// Sections lists the sections in reading order.
func (d *Document) Sections() ([]lauda.Section, error) {
	_, body, _, err := d.mainBody()
	if err != nil {
		return nil, err
	}
	var sections []lauda.Section
	body.Walk(func(node *xmltree.Node) bool {
		switch word(node) {
		case "sectPr":
			sections = append(sections, &section{doc: d, node: node})
			return false
		case "pPrChange": // formatting from before a tracked change
			return false
		}
		return true
	})
	return sections, nil
}

// AddSection ends the current section where the document ends now and starts a
// new one, on a new page. The new section has the same pages as the previous
// one and shows its headers and footers until it gets its own.
func (d *Document) AddSection(style ...lauda.PageStyle) (lauda.Section, error) {
	if err := document.CheckPage(first(style)); err != nil {
		return nil, err
	}
	b, body, last, err := d.mainBody()
	if err != nil {
		return nil, err
	}

	// The paragraph that closes the previous section: the last one of the body,
	// or a new one if the body ends with something else.
	var closing *xmltree.Node
	for _, child := range body.Children() {
		if child.Kind() == xmltree.ElementKind && child != last {
			closing = child
		}
	}
	if closing == nil || word(closing) != "p" || sectionOf(closing) != nil {
		closing = b.el("p")
		last.InsertBefore(closing)
	}
	properties := childNamed(closing, "pPr")
	if properties == nil {
		properties = b.el("pPr")
		closing.Prepend(properties)
	}

	next := last.Clone()
	for _, child := range next.Children() {
		switch child.Name().Local {
		case "headerReference", "footerReference", "type", "titlePg", "sectPrChange":
			child.Remove()
		case "pgNumType":
			// The numbers go on from the previous section, written the same way.
			child.RemoveAttr(b.prefix + "start")
			if len(child.Attrs()) == 0 {
				child.Remove()
			}
		}
	}
	// The element of the previous section moves, so that a Section obtained
	// before keeps pointing to the same pages.
	if change := childNamed(properties, "pPrChange"); change != nil {
		change.InsertBefore(last)
	} else {
		properties.Append(last)
	}
	body.Append(next)
	d.core.Changed(d.mainPart)

	s := &section{doc: d, node: next}
	if len(style) > 0 {
		s.SetPage(style[0])
	}
	return s, nil
}

// sectionOf returns the w:sectPr a paragraph holds, or nil.
func sectionOf(paragraph *xmltree.Node) *xmltree.Node {
	if properties := childNamed(paragraph, "pPr"); properties != nil {
		return childNamed(properties, "sectPr")
	}
	return nil
}

// number reads a numeric attribute, whatever its prefix.
func number(node *xmltree.Node, attribute string) int {
	if node != nil {
		for _, a := range node.Attrs() {
			if a.Name.Local == attribute {
				n, _ := strconv.Atoi(a.Value)
				return n
			}
		}
	}
	return 0
}

// SetPage changes the pages of the section. A problem is reported on Save.
func (s *section) SetPage(style lauda.PageStyle) {
	b, _, err := s.doc.builder(s.doc.mainPart)
	if err != nil {
		s.doc.core.Fail(err)
		return
	}
	if err := document.CheckPage(style); err != nil {
		s.doc.core.Fail(err)
		return
	}
	set := func(node *xmltree.Node, name string, value int) {
		node.SetAttr(b.prefix+name, strconv.Itoa(value))
	}

	if style.Size != (lauda.PaperSize{}) || style.Orientation != lauda.OrientationDefault {
		page := s.property(b, "pgSz")
		width, height := number(page, "w"), number(page, "h")
		if width == 0 || height == 0 {
			width, height = inTwips(lauda.A4.Width), inTwips(lauda.A4.Height)
		}
		wide := width > height
		if style.Size != (lauda.PaperSize{}) {
			width, height = inTwips(style.Size.Width), inTwips(style.Size.Height)
			// A paper given upright keeps a section that was lying down that way.
			wide = width > height || (wide && width < height)
		}
		if style.Orientation != lauda.OrientationDefault {
			wide = style.Orientation == lauda.Landscape
		}
		if wide != (width > height) {
			width, height = height, width
		}
		set(page, "w", width)
		set(page, "h", height)
		if wide {
			page.SetAttr(b.prefix+"orient", "landscape")
		} else {
			page.RemoveAttr(b.prefix + "orient")
		}
	}

	if style.Margins != nil || style.HeaderDistance != 0 || style.FooterDistance != 0 {
		isNew := childNamed(s.node, "pgMar") == nil
		margins := s.property(b, "pgMar")
		if isNew { // the format requires the seven values
			for _, d := range []struct {
				name  string
				value int
			}{{"top", 1134}, {"right", 1134}, {"bottom", 1134}, {"left", 1134}, {"header", 567}, {"footer", 567}, {"gutter", 0}} {
				set(margins, d.name, d.value)
			}
		}
		if m := style.Margins; m != nil {
			set(margins, "top", inTwips(m.Top))
			set(margins, "right", inTwips(m.Right))
			set(margins, "bottom", inTwips(m.Bottom))
			set(margins, "left", inTwips(m.Left))
		}
		if style.HeaderDistance > 0 {
			set(margins, "header", inTwips(style.HeaderDistance))
		}
		if style.FooterDistance > 0 {
			set(margins, "footer", inTwips(style.FooterDistance))
		}
	}

	if style.FirstNumber > 0 {
		set(s.property(b, "pgNumType"), "start", style.FirstNumber)
	}
	if style.NumberFormat != lauda.FormatDefault {
		s.property(b, "pgNumType").SetAttr(b.prefix+"fmt", pageNumberFormats[style.NumberFormat])
	}
	if style.Columns > 0 || style.ColumnGap > 0 {
		s.setColumns(b, style.Columns, style.ColumnGap)
	}
	s.setBorders(b, style.Borders)
	if value, ok := pageAlignments[style.VAlign]; ok {
		s.property(b, "vAlign").SetAttr(b.prefix+"val", value)
	}
	if style.Continuous {
		s.property(b, "type").SetAttr(b.prefix+"val", "continuous")
	}
	s.doc.core.Changed(s.doc.mainPart)
}

var (
	pageNumberFormats = map[lauda.NumberFormat]string{
		lauda.FormatDecimal: "decimal", lauda.FormatLowerRoman: "lowerRoman", lauda.FormatUpperRoman: "upperRoman",
		lauda.FormatLowerLetter: "lowerLetter", lauda.FormatUpperLetter: "upperLetter",
	}
	pageAlignments = map[lauda.VAlign]string{lauda.VAlignTop: "top", lauda.VAlignMiddle: "center", lauda.VAlignBottom: "bottom"}
)

// setColumns changes the number of columns, the space between them, or both.
func (s *section) setColumns(b *builder, count int, gap lauda.Length) {
	columns := s.property(b, "cols")
	if count > 0 {
		// Columns of different widths give way to equal ones.
		for _, child := range slices.Clone(columns.Children()) {
			child.Remove()
		}
		columns.RemoveAttr(b.prefix + "equalWidth")
		columns.RemoveAttr(b.prefix + "num")
		if count > 1 {
			columns.SetAttr(b.prefix+"num", strconv.Itoa(count))
		}
		if count > 1 && gap == 0 && number(columns, "space") == 0 {
			gap = document.DefaultColumnGap
		}
	}
	if gap > 0 {
		columns.SetAttr(b.prefix+"space", twips(gap))
	}
}

// setBorders draws the sides that were asked, 4 points away from the text.
func (s *section) setBorders(b *builder, borders lauda.Borders) {
	next := b.el("pgBorders")
	for i, side := range []lauda.Border{borders.Top, borders.Left, borders.Bottom, borders.Right} {
		if line := b.border(borderOrder[i], side, "4"); line != nil {
			next.Append(line)
		}
	}
	switch old := childNamed(s.node, "pgBorders"); {
	case len(next.Children()) == 0:
	case old == nil:
		document.InsertAfterAny(s.node, next, sectionOrder[:slices.Index(sectionOrder, "pgBorders")])
	default:
		mergeBorders(old, next)
	}
}
