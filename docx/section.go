package docx

// Sections. Word describes a section in a w:sectPr placed at its end: the one
// of the last section is the last element of the body, the others live inside
// the paragraph that closes them.

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/xmltree"
)

type section struct {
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

// insertAfterAny puts node after the elements named in predecessors, which are
// the ones the schema places before it.
func insertAfterAny(parent, node *xmltree.Node, predecessors []string) {
	for _, child := range parent.Children() {
		if child.Kind() == xmltree.ElementKind && !slices.Contains(predecessors, child.Name().Local) {
			child.InsertBefore(node)
			return
		}
	}
	parent.Append(node)
}

// property returns the child of the w:sectPr, creating it in its place.
func (s *section) property(b *builder, name string) *xmltree.Node {
	if node := childNamed(s.node, name); node != nil {
		return node
	}
	node := b.el(name)
	insertAfterAny(s.node, node, sectionOrder[:slices.Index(sectionOrder, name)+1])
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
		last = b.el("sectPr")
		body.Append(last)
		d.Changed(d.mainPart)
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
		case "headerReference", "footerReference", "type", "titlePg", "pgNumType", "sectPrChange":
			child.Remove()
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
	d.Changed(d.mainPart)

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
		s.doc.Fail(err)
		return
	}
	if err := checkPage(style); err != nil {
		s.doc.Fail(err)
		return
	}
	set := func(node *xmltree.Node, name string, value int) {
		node.SetAttr(b.prefix+name, strconv.Itoa(value))
	}

	if style.Size != (lauda.PaperSize{}) || style.Orientation != lauda.OrientationDefault {
		page := s.property(b, "pgSz")
		width, height := number(page, "w"), number(page, "h")
		if width == 0 || height == 0 {
			width, height = lauda.A4.Width.Twips(), lauda.A4.Height.Twips()
		}
		wide := width > height
		if style.Size != (lauda.PaperSize{}) {
			width, height = style.Size.Width.Twips(), style.Size.Height.Twips()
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
			set(margins, "top", m.Top.Twips())
			set(margins, "right", m.Right.Twips())
			set(margins, "bottom", m.Bottom.Twips())
			set(margins, "left", m.Left.Twips())
		}
		if style.HeaderDistance > 0 {
			set(margins, "header", style.HeaderDistance.Twips())
		}
		if style.FooterDistance > 0 {
			set(margins, "footer", style.FooterDistance.Twips())
		}
	}

	if style.FirstNumber > 0 {
		set(s.property(b, "pgNumType"), "start", style.FirstNumber)
	}
	s.doc.Changed(s.doc.mainPart)
}

func checkPage(style lauda.PageStyle) error {
	lengths := []lauda.Length{style.HeaderDistance, style.FooterDistance, style.Size.Width, style.Size.Height}
	if m := style.Margins; m != nil {
		lengths = append(lengths, m.Top, m.Right, m.Bottom, m.Left)
	}
	if slices.ContainsFunc(lengths, func(l lauda.Length) bool { return l < 0 }) || style.FirstNumber < 0 {
		return fmt.Errorf("%w: negative page value", lauda.ErrInvalidStyle)
	}
	if (style.Size.Width == 0) != (style.Size.Height == 0) {
		return fmt.Errorf("%w: paper needs width and height", lauda.ErrInvalidStyle)
	}
	return nil
}
