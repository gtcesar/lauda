package docx

// Borders, background and tab stops of a paragraph.

import (
	"math"
	"slices"
	"strconv"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/document"
	"github.com/gtcesar/lauda/internal/xmltree"
)

// The order the schema asks for inside w:pBdr.
var borderOrder = []string{"top", "left", "bottom", "right", "between", "bar"}

// decoration appends the borders and the background to a w:pPr.
func (b *builder) decoration(props *xmltree.Node, s lauda.ParagraphStyle) {
	borders := b.el("pBdr")
	sides := []lauda.Border{s.Borders.Top, s.Borders.Left, s.Borders.Bottom, s.Borders.Right}
	for i, side := range sides {
		// The distance to the text, in points: what Word uses.
		space := "1"
		if i%2 == 1 {
			space = "4"
		}
		if line := b.border(borderOrder[i], side, space); line != nil {
			borders.Append(line)
		}
	}
	appendIfFilled(props, borders)
	if s.Background != "" {
		if color, ok := b.color(s.Background); ok {
			props.Append(b.el("shd", "val", "clear", "color", "auto", "fill", color))
		}
	}
}

// border builds one side, or nil when nothing was said about it.
func (b *builder) border(name string, side lauda.Border, space string) *xmltree.Node {
	switch {
	case side == (lauda.Border{}):
		return nil
	case side.None:
		return b.el(name, "val", "nil")
	}
	width, color := document.Line(side)
	if color == "" {
		color = "auto"
	}
	// The width of a border is counted in eighths of a point.
	eighths := int(math.Round(float64(width) / float64(lauda.Pt(1)) * 8))
	return b.el(name, "val", "single", "sz", strconv.Itoa(eighths), "space", space, "color", color)
}

// mergeBorders replaces in old the sides that next speaks about.
func mergeBorders(old, next *xmltree.Node) {
	for _, side := range next.Children() {
		name := side.Name().Local
		// "start" and "end" are other names of left and right.
		for _, other := range map[string][]string{"left": {"start"}, "right": {"end"}}[name] {
			if node := childNamed(old, other); node != nil {
				node.Remove()
			}
		}
		if current := childNamed(old, name); current != nil {
			current.ReplaceWith(side)
			continue
		}
		document.InsertAfterAny(old, side, borderOrder[:slices.Index(borderOrder, name)])
	}
}

var (
	tabAligns  = map[lauda.TabAlign]string{lauda.TabLeft: "left", lauda.TabCenter: "center", lauda.TabRight: "right", lauda.TabDecimal: "decimal"}
	tabLeaders = map[lauda.TabLeader]string{lauda.LeaderDots: "dot", lauda.LeaderDashes: "hyphen", lauda.LeaderLine: "underscore"}
)

// tabStops builds the w:tabs, which Word wants from left to right.
func (b *builder) tabStops(tabs []lauda.Tab) *xmltree.Node {
	node := b.el("tabs")
	sorted := slices.SortedStableFunc(slices.Values(tabs), func(x, y lauda.Tab) int {
		return int(x.Position - y.Position)
	})
	for _, tab := range sorted {
		stop := b.el("tab", "val", tabAligns[tab.Align])
		if leader := tabLeaders[tab.Leader]; leader != "" {
			stop.SetAttr(b.prefix+"leader", leader)
		}
		stop.SetAttr(b.prefix+"pos", twips(tab.Position))
		node.Append(stop)
	}
	return node
}
