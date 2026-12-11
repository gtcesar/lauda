package odt

// Walking through what a document already has.

import (
	"slices"
	"strconv"
	"strings"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/xmltree"
)

// Blocks lists the paragraphs and tables of the container. See lauda.Container.
func (c *container) Blocks() []lauda.Block {
	if c.place {
		return nil
	}
	var found []lauda.Block
	var walk func(parent *xmltree.Node)
	walk = func(parent *xmltree.Node) {
		for _, child := range parent.Children() {
			name := textName(child)
			switch {
			case name == "p" || name == "h":
				found = append(found, &paragraph{builder: c.builder, node: child})
			case child.Is("table:table"):
				found = append(found, &table{builder: c.builder, node: child, existing: true})
			case name == "section" || name == "list" || name == "list-item" || name == "list-header" ||
				name == "numbered-paragraph" || child.Is("style:region-left") ||
				child.Is("style:region-center") || child.Is("style:region-right"):
				walk(child)
			case name == "table-of-content" || strings.HasSuffix(name, "-index") || name == "bibliography":
				// The entries are generated; the title is not.
				for _, body := range child.Children() {
					if textName(body) != "index-body" {
						continue
					}
					for _, title := range body.Children() {
						if textName(title) == "index-title" {
							walk(title)
						}
					}
				}
			}
		}
	}
	walk(c.parent)
	return found
}

// Text returns what the paragraph reads as.
func (p *paragraph) Text() string { return p.doc.core.PlainText(p.node) }

// attributeOf reads an attribute of the text namespace by its local name.
func attributeOf(node *xmltree.Node, local string) string {
	value, _ := node.Attr(node.Name().Prefix + ":" + local)
	return value
}

// Style returns the name of the paragraph style.
func (p *paragraph) Style() string {
	name := attributeOf(p.node, "style-name")
	// A style made for formatting applied by hand stands for its parent.
	automatic := childElement(p.root, "office:automatic-styles")
	paragraphStyle := func(style *xmltree.Node) bool {
		own, _ := style.Attr("style:name")
		family, _ := style.Attr("style:family")
		return style.Is("style:style") && own == name && family == "paragraph"
	}
	if first := namedChild(automatic, "style:style", name); first != nil {
		// Styles of other families may have the same name: the one of this
		// paragraph is looked for among them only if the first is not it.
		style := first
		if !paragraphStyle(first) {
			all := childrenOf(automatic)
			if i := slices.IndexFunc(all, paragraphStyle); i >= 0 {
				style = all[i]
			} else {
				style = nil
			}
		}
		if style != nil {
			name, _ = style.Attr("style:parent-style-name")
		}
	}
	if name == "" {
		return ""
	}
	found, err := p.doc.findStyle(name, false)
	if err != nil || found == nil {
		return name
	}
	return found.Name
}

func childrenOf(node *xmltree.Node) []*xmltree.Node {
	if node == nil {
		return nil
	}
	return node.Children()
}

// HeadingLevel returns the outline level of a heading.
func (p *paragraph) HeadingLevel() int {
	if textName(p.node) != "h" {
		return 0
	}
	level, err := strconv.Atoi(attributeOf(p.node, "outline-level"))
	if err != nil || level < 1 {
		return 1
	}
	return min(level, 9)
}

// Rows lists the rows of the table.
func (t *table) Rows() []lauda.Row {
	var rows []lauda.Row
	for _, node := range tableRows(t.node) {
		rows = append(rows, &row{builder: t.builder, table: t, node: node, existing: true})
	}
	return rows
}

// Cells lists the cells of the row, without the places covered by merged ones.
func (r *row) Cells() []lauda.Cell {
	var cells []lauda.Cell
	for _, child := range r.node.Children() {
		if !child.Is("table:table-cell") {
			continue
		}
		cell := &container{builder: r.builder, parent: child}
		// A single bare paragraph only holds the place.
		var elements []*xmltree.Node
		for _, content := range child.Children() {
			if content.Kind() == xmltree.ElementKind {
				elements = append(elements, content)
			}
		}
		if len(elements) == 1 && emptyParagraph(elements[0]) {
			cell.placeholder = elements[0]
		}
		cells = append(cells, cell)
	}
	return cells
}
