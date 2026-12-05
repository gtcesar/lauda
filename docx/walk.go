package docx

// Walking through what a document already has.

import (
	"slices"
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
	var fields tocFields
	var walk func(parent *xmltree.Node)
	walk = func(parent *xmltree.Node) {
		if parent == nil {
			return
		}
		for _, child := range parent.Children() {
			switch word(child) {
			case "p":
				entry := fields.read(child)
				if !entry && !c.deleted(child) {
					found = append(found, &paragraph{builder: c.builder, node: child})
				}
			case "tbl":
				found = append(found, &table{builder: c.builder, node: child,
					grid: childNamed(child, "tblGrid"), pending: map[int]span{}, existing: true})
			case "sdt":
				walk(childNamed(child, "sdtContent"))
			case "sdtContent", "customXml", "ins", "moveTo", "smartTag":
				walk(child)
			default:
				// Of the forms kept for older programs, only the first is read.
				if child.Kind() == xmltree.ElementKind && child.Namespace() == compatibilityNamespace &&
					child.Name().Local == "AlternateContent" {
					walk(childNamed(child, "Choice"))
				}
			}
		}
	}
	walk(c.parent)
	return found
}

// deleted reports a paragraph that a tracked change took away entirely.
func (c *container) deleted(paragraph *xmltree.Node) bool {
	mark := childNamed(childNamed(childNamed(paragraph, "pPr"), "rPr"), "del")
	return mark != nil && c.doc.core.PlainText(paragraph) == "" && holds(paragraph) == "a tracked deletion"
}

// tocFields follows the fields that cross paragraphs, to know which ones are
// the generated entries of a table of contents.
type tocFields struct {
	open []string // instruction of each field not yet closed
}

func (f *tocFields) inContents() bool {
	return slices.ContainsFunc(f.open, func(instruction string) bool {
		words := strings.Fields(instruction)
		return len(words) > 0 && words[0] == "TOC"
	})
}

// read goes through the fields of a paragraph and reports an entry: a paragraph
// of a table of contents that has no text of its own after it.
func (f *tocFields) read(paragraph *xmltree.Node) (entry bool) {
	entry = f.inContents()
	reading := false // between the start of a field and its result
	after := false   // text that follows the end of the contents
	paragraph.Walk(func(node *xmltree.Node) bool {
		switch word(node) {
		case "fldChar":
			switch attribute(node, "fldCharType") {
			case "begin":
				f.open, reading = append(f.open, ""), true
			case "separate":
				reading = false
				entry = entry || f.inContents()
			case "end":
				entry = entry || f.inContents()
				if len(f.open) > 0 {
					f.open = f.open[:len(f.open)-1]
				}
				reading = false
			}
		case "instrText":
			if reading && len(f.open) > 0 {
				f.open[len(f.open)-1] += node.Text()
			}
		case "t":
			after = after || entry && !f.inContents() && node.Text() != ""
		}
		return true
	})
	return entry && !after
}

// Text returns what the paragraph reads as.
func (p *paragraph) Text() string { return p.doc.core.PlainText(p.node) }

// Style returns the name of the paragraph style.
func (p *paragraph) Style() string {
	id := attribute(childNamed(childNamed(p.node, "pPr"), "pStyle"), "val")
	if id == "" {
		return ""
	}
	found, err := p.doc.findStyle(id, false)
	if err != nil || found == nil {
		return id
	}
	return shownName(*found)
}

// HeadingLevel returns the outline level, from the paragraph or its style.
func (p *paragraph) HeadingLevel() int {
	list, err := p.doc.styleList()
	if err != nil {
		return 0
	}
	styles := map[string]styleEntry{}
	for _, s := range list {
		if !s.Character {
			styles[s.ID] = s
		}
	}
	return outlineLevel(p.node, styles)
}

// tracked reports a row or cell removed by a tracked change.
func tracked(node *xmltree.Node, properties string, marks ...string) bool {
	props := childNamed(node, properties)
	return slices.ContainsFunc(marks, func(mark string) bool { return childNamed(props, mark) != nil })
}

// Rows lists the rows of the table.
func (t *table) Rows() []lauda.Row {
	var rows []lauda.Row
	for _, node := range tableRows(t.node) {
		if !tracked(node, "trPr", "del", "moveFrom") {
			rows = append(rows, &row{builder: t.builder, table: t, node: node, existing: true})
		}
	}
	return rows
}

// Cells lists the cells of the row, without the continuation of merged ones.
func (r *row) Cells() []lauda.Cell {
	var cells []lauda.Cell
	var walk func(node *xmltree.Node)
	walk = func(node *xmltree.Node) {
		for _, child := range node.Children() {
			switch word(child) {
			case "tc":
				merge := childNamed(childNamed(child, "tcPr"), "vMerge")
				if merge != nil && attribute(merge, "val") != "restart" || tracked(child, "tcPr", "cellDel") {
					continue
				}
				cell := &container{builder: r.builder, parent: child, cell: true}
				// A single bare paragraph only holds the place.
				var elements []*xmltree.Node
				for _, content := range child.Children() {
					if content.Kind() == xmltree.ElementKind && word(content) != "tcPr" {
						elements = append(elements, content)
					}
				}
				if len(elements) == 1 && word(elements[0]) == "p" && onlyProperties(elements[0]) &&
					childNamed(childNamed(elements[0], "pPr"), "sectPr") == nil {
					cell.placeholder = elements[0]
				}
				cells = append(cells, cell)
			case "sdt", "sdtContent", "customXml": // wrappers around cells
				walk(child)
			}
		}
	}
	walk(r.node)
	return cells
}
