package odt

// Borders, background and tab stops of a paragraph.

import (
	"slices"
	"strconv"
	"strings"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/document"
	"github.com/gtcesar/lauda/internal/xmltree"
)

var sides = []string{"top", "left", "bottom", "right"}

// borderValue is the value of a fo:border attribute, or "" when nothing was said.
func borderValue(border lauda.Border) string {
	switch {
	case border == (lauda.Border{}):
		return ""
	case border.None:
		return "none"
	}
	width, color := document.Line(border)
	if color == "" {
		color = "000000"
	}
	points := strconv.FormatFloat(float64(width)/float64(lauda.Pt(1)), 'f', -1, 64)
	return points + "pt solid #" + color
}

// decoration writes the borders and the background of a paragraph.
func (b *builder) decoration(props *xmltree.Node, s lauda.ParagraphStyle) {
	// The distance to the text, in points: what Word uses.
	for i, border := range []lauda.Border{s.Borders.Top, s.Borders.Left, s.Borders.Bottom, s.Borders.Right} {
		value := borderValue(border)
		if value == "" {
			continue
		}
		props.SetAttr("fo:border-"+sides[i], value)
		if !border.None {
			space := lauda.Pt(1)
			if i%2 == 1 {
				space = lauda.Pt(4)
			}
			props.SetAttr("fo:padding-"+sides[i], centimetres(space))
		}
	}
	if s.Background != "" {
		if color, ok := b.color(s.Background); ok {
			props.SetAttr("fo:background-color", color)
		}
	}
}

// tabStops builds the style:tab-stops. Here a position is counted from the
// left indent of the paragraph, unless the settings of the document say
// otherwise.
func (b *builder) tabStops(tabs []lauda.Tab, indent lauda.Length) *xmltree.Node {
	if !b.doc.tabsFromIndent() {
		indent = 0
	}
	node := b.el("style:tab-stops")
	sorted := slices.SortedStableFunc(slices.Values(tabs), func(x, y lauda.Tab) int {
		return int(x.Position - y.Position)
	})
	for _, tab := range sorted {
		stop := b.el("style:tab-stop", "style:position", centimetres(tab.Position-indent))
		switch tab.Align {
		case lauda.TabCenter:
			stop.SetAttr("style:type", "center")
		case lauda.TabRight:
			stop.SetAttr("style:type", "right")
		case lauda.TabDecimal:
			separator := tab.Separator
			if separator == 0 {
				separator = '.'
			}
			stop.SetAttr("style:type", "char")
			stop.SetAttr("style:char", string(separator))
		}
		leader := map[lauda.TabLeader][2]string{
			lauda.LeaderDots: {"dotted", "."}, lauda.LeaderDashes: {"dash", "-"}, lauda.LeaderLine: {"solid", "_"},
		}
		if l, ok := leader[tab.Leader]; ok {
			stop.SetAttr("style:leader-style", l[0])
			stop.SetAttr("style:leader-text", l[1])
		}
		node.Append(stop)
	}
	return node
}

// tabsFromIndent reads the setting that says where tab positions start. Without
// it they start at the indent.
func (d *Document) tabsFromIndent() bool {
	if !d.core.Package.Has("settings.xml") {
		return true
	}
	tree, err := d.core.Tree("settings.xml")
	if err != nil {
		return true
	}
	from := true
	tree.Root().Walk(func(node *xmltree.Node) bool {
		if name, _ := node.Attr("config:name"); name == "TabsRelativeToIndent" {
			from = !strings.Contains(string(node.Bytes()), ">false<")
		}
		return true
	})
	return from
}

// moveTabs shifts the tab stops of props. Without any of its own, it takes those
// of the style of the given name, which may be empty.
func (b *builder) moveTabs(props *xmltree.Node, name string, by lauda.Length) {
	stops := childElement(props, "style:tab-stops")
	if stops == nil {
		inherited := b.inherited(name, func(style *xmltree.Node) *xmltree.Node {
			return childElement(childElement(style, "style:paragraph-properties"), "style:tab-stops")
		})
		if inherited == nil {
			return
		}
		stops = inherited.Clone()
		props.Prepend(stops)
	}
	for _, stop := range stops.Children() {
		if value, ok := stop.Attr("style:position"); ok {
			stop.SetAttr("style:position", centimetres(parseLength(value)+by))
		}
	}
}

// indentOf is the left indent a paragraph style has, its parents included.
func (b *builder) indentOf(name string) lauda.Length {
	style := b.inherited(name, func(style *xmltree.Node) *xmltree.Node {
		if _, ok := childAttr(style, "style:paragraph-properties", "fo:margin-left"); ok {
			return style
		}
		return nil
	})
	if style == nil {
		return 0
	}
	value, _ := childAttr(style, "style:paragraph-properties", "fo:margin-left")
	return parseLength(value)
}

// inherited returns what find gives for the first style that has it, going from
// the style of that name to its parents.
func (b *builder) inherited(name string, find func(*xmltree.Node) *xmltree.Node) *xmltree.Node {
	var named *xmltree.Node
	if b.doc.core.Package.Has(stylesName) {
		if tree, err := b.doc.core.Tree(stylesName); err == nil {
			named = childElement(tree.Root(), "office:styles")
		}
	}
	seen := map[string]bool{}
	for name != "" && !seen[name] {
		seen[name] = true
		style := namedChild(childElement(b.root, "office:automatic-styles"), "style:style", name)
		if style == nil {
			style = namedChild(named, "style:style", name)
		}
		if style == nil {
			break
		}
		if found := find(style); found != nil {
			return found
		}
		name, _ = style.Attr("style:parent-style-name")
	}
	return nil
}

// filled reports properties that say something.
func filled(props *xmltree.Node) bool {
	return len(props.Attrs())+len(props.Children()) > 0
}

// mergeProperties writes in props what changes says, leaving the rest.
func mergeProperties(props, changes *xmltree.Node) {
	// "fo:border" speaks of the four sides at once. Before one of them can
	// change, it is written side by side.
	for _, shorthand := range []string{"fo:border", "fo:padding"} {
		value, ok := props.Attr(shorthand)
		touched := slices.ContainsFunc(sides, func(side string) bool {
			_, found := changes.Attr(shorthand + "-" + side)
			return found
		})
		if !ok || !touched {
			continue
		}
		value = strings.Clone(value)
		props.RemoveAttr(shorthand)
		for _, side := range sides {
			if _, found := props.Attr(shorthand + "-" + side); !found {
				props.SetAttr(shorthand+"-"+side, value)
			}
		}
	}
	// Attributes that would win over the ones about to be set.
	if _, ok := changes.Attr("fo:line-height"); ok {
		props.RemoveAttr("style:line-height-at-least")
		props.RemoveAttr("style:line-spacing")
	}
	if _, ok := changes.Attr("fo:text-indent"); ok {
		props.RemoveAttr("style:auto-text-indent")
	}
	for _, a := range changes.Attrs() {
		props.SetAttr(a.Name.String(), a.Value)
	}
	for _, child := range changes.Children() {
		if old := childElement(props, child.Name().String()); old != nil {
			old.Remove()
		}
		// style:tab-stops comes first.
		props.Prepend(child.Clone())
	}
}
