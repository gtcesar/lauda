package docx

// Rows of a table that is already in the document: removing one and adding one
// that looks like the last.

import (
	"fmt"
	"slices"
	"strings"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/document"
	"github.com/gtcesar/lauda/internal/xmltree"
)

// gridCell is a w:tc and where it stands in the grid of the table.
type gridCell struct {
	node         *xmltree.Node
	column, span int
	merge        string // "", "restart" or "continue"
}

// rowCells lists every cell of a row, continuations of merged ones included.
func rowCells(row *xmltree.Node) []gridCell {
	column := number(childNamed(childNamed(row, "trPr"), "gridBefore"), "val")
	var cells []gridCell
	var walk func(node *xmltree.Node)
	walk = func(node *xmltree.Node) {
		for _, child := range node.Children() {
			switch word(child) {
			case "tc":
				props := childNamed(child, "tcPr")
				cell := gridCell{node: child, column: column, span: max(number(childNamed(props, "gridSpan"), "val"), 1)}
				if merge := childNamed(props, "vMerge"); merge != nil {
					cell.merge = "continue"
					if attribute(merge, "val") == "restart" {
						cell.merge = "restart"
					}
				}
				column += cell.span
				cells = append(cells, cell)
			case "sdt", "sdtContent", "customXml": // wrappers around cells
				walk(child)
			}
		}
	}
	walk(row)
	return cells
}

// cellAt finds the cell that starts in a column.
func cellAt(row *xmltree.Node, column int) (gridCell, bool) {
	for _, cell := range rowCells(row) {
		if cell.column == column {
			return cell, true
		}
	}
	return gridCell{}, false
}

// hidesNothing reports a continuation cell with nothing the merge could be hiding.
func hidesNothing(cell *xmltree.Node) bool {
	empty := !bookmarked(cell)
	cell.Walk(func(node *xmltree.Node) bool {
		switch {
		case node == cell:
		case node.Kind() == xmltree.TextKind:
			empty = empty && strings.TrimSpace(node.Text()) == ""
		case node.Kind() != xmltree.ElementKind:
		case word(node) == "tcPr" || word(node) == "pPr" || word(node) == "rPr" ||
			word(node) == "bookmarkStart" || word(node) == "bookmarkEnd":
			return false
		case word(node) != "p" && word(node) != "r" && word(node) != "t" && word(node) != "proofErr":
			empty = false
		}
		return empty
	})
	return empty
}

// copyChildren appends to target copies of the children not named in skip.
func copyChildren(target, source *xmltree.Node, skip ...string) {
	if source == nil {
		return
	}
	for _, child := range source.Children() {
		if child.Kind() == xmltree.ElementKind && !slices.Contains(skip, word(child)) {
			target.Append(child.Clone())
		}
	}
}

// emptyLike is an empty paragraph formatted as the first one of a cell. The
// formatting of its text is kept on the paragraph mark.
func (b *builder) emptyLike(cell *xmltree.Node) *xmltree.Node {
	var model *xmltree.Node
	cell.Walk(func(node *xmltree.Node) bool {
		if model == nil && word(node) == "p" {
			model = node
		}
		return model == nil && word(node) != "tbl"
	})
	paragraph, props, mark := b.el("p"), b.el("pPr"), b.el("rPr")
	if model == nil {
		return paragraph
	}
	own := childNamed(model, "pPr")
	copyChildren(props, own, "rPr", "sectPr", "pPrChange")
	source := childNamed(own, "rPr")
	if runs := textRuns(model); len(runs) > 0 {
		source = childNamed(runs[0], "rPr")
	}
	copyChildren(mark, source, "ins", "del", "moveFrom", "moveTo", "rPrChange")
	appendIfFilled(props, mark)
	appendIfFilled(paragraph, props)
	return paragraph
}

// lastRow is the last row of a table that is not a tracked deletion, or nil. It
// is the last one tableRows lists, found from the end.
func lastRow(table *xmltree.Node) *xmltree.Node {
	for child := range table.Backward() {
		switch {
		case word(child) == "tbl": // a table inside this one has its own rows
		case word(child) == "tr":
			if !tracked(child, "trPr", "del", "moveFrom") {
				return child
			}
		default:
			if found := lastRow(child); found != nil {
				return found
			}
		}
	}
	return nil
}

// newRow appends to a table of the document a row like its last one, with its
// cells empty.
func (t *table) newRow(s lauda.RowStyle) lauda.Row {
	node := t.el("tr")
	model := lastRow(t.node)
	if model == nil {
		t.doc.core.Fail(fmt.Errorf("%w: table without a row to follow", lauda.ErrUnsupported))
		return &row{builder: t.builder, table: t, node: node, existing: true}
	}
	if s.Header && !isHeader(model) {
		t.doc.core.Fail(fmt.Errorf("%w: a header row after the others", lauda.ErrUnsupported))
		s.Header = false
	}
	if exceptions := childNamed(model, "tblPrEx"); exceptions != nil {
		node.Append(exceptions.Clone())
	}

	props := t.el("trPr")
	skip := []string{"ins", "del", "trPrChange", "tblHeader"}
	if s.NoSplit {
		skip = append(skip, "cantSplit")
	}
	if s.Height > 0 {
		skip = append(skip, "trHeight")
	}
	copyChildren(props, childNamed(model, "trPr"), skip...)
	if s.NoSplit {
		props.Append(t.el("cantSplit"))
	}
	if s.Height > 0 {
		props.Append(t.height(s))
	}
	if s.Header {
		props.Append(t.el("tblHeader"))
	}
	appendIfFilled(node, props)

	// The rows above are only read for a merge that comes from them: a long
	// table is not listed for each row added to it.
	var all []*xmltree.Node
	for _, cell := range rowCells(model) {
		// A continuation is empty: what it looks like is in the first cell.
		source := cell.node
		if cell.merge == "continue" && all == nil {
			all = tableRows(t.node)
		}
		for at := slices.Index(all, model) - 1; cell.merge == "continue" && at >= 0; at-- {
			above, ok := cellAt(all[at], cell.column)
			if !ok || above.merge == "" {
				break
			}
			if source = above.node; above.merge == "restart" {
				break
			}
		}
		added, cellProps := t.el("tc"), t.el("tcPr")
		copyChildren(cellProps, childNamed(source, "tcPr"),
			"vMerge", "hMerge", "cellIns", "cellDel", "cellMerge", "tcPrChange")
		appendIfFilled(added, cellProps)
		added.Append(t.emptyLike(source))
		node.Append(added)
	}

	// After whatever wraps the last row, such as a content control.
	unit := model
	for unit.Parent() != t.node {
		unit = unit.Parent()
	}
	unit.InsertAfter(node)
	t.doc.core.Changed(t.part)
	return &row{builder: t.builder, table: t, node: node, existing: true}
}

// Remove takes the row out of its table. See lauda.Row.
func (r *row) Remove() error {
	if err := r.attached(r.node, "tr"); err != nil {
		return err
	}
	table := r.node.Parent()
	for table != nil && word(table) != "tbl" {
		table = table.Parent()
	}
	if table == nil {
		return fmt.Errorf("%w: row outside a table", lauda.ErrWrongFormat)
	}
	rows := tableRows(table)
	if len(rows) == 1 {
		return r.remove(table, "tbl")
	}

	// A merged cell that starts here goes down, with its content, to the next
	// row of the merge.
	type move struct{ from, to *xmltree.Node }
	var moves []move
	moving := map[*xmltree.Node]bool{}
	if at := slices.Index(rows, r.node); at+1 < len(rows) {
		for _, cell := range rowCells(r.node) {
			if below, ok := cellAt(rows[at+1], cell.column); ok && cell.merge == "restart" && below.merge == "continue" {
				moves = append(moves, move{cell.node, below.node})
				moving[cell.node] = true
			}
		}
	}
	var gone []*xmltree.Node // what disappears with the row
	for _, child := range r.node.Children() {
		if !moving[child] {
			gone = append(gone, child)
		}
	}
	what := ""
	for _, node := range gone {
		if what == "" {
			what = holds(node)
		}
	}
	if what == "" {
		what = uncopiable(gone)
	}
	if what != "" {
		return fmt.Errorf("%w: cannot remove a row that holds %s", lauda.ErrUnsupported, what)
	}
	for _, m := range moves {
		if !hidesNothing(m.to) {
			return fmt.Errorf("%w: cannot remove a row over a merged cell that hides content", lauda.ErrUnsupported)
		}
	}

	// With its properties, which say where the merge starts and how it looks.
	for _, m := range moves {
		for _, child := range m.to.Children() {
			child.Remove()
		}
		m.to.Append(m.from.Children()...)
	}
	unit := r.node
	for parent := unit.Parent(); parent != table && blockWrappers[word(parent)] && onlyContent(parent, unit); parent = unit.Parent() {
		unit = parent
	}
	unit.Remove()
	r.doc.core.Removed(unit)
	r.doc.bookmarks = nil // read again, without the ones just dropped
	r.doc.core.Changed(r.part)
	return nil
}

// claim returns the empty paragraph of a cell to be written in, keeping its
// formatting.
func (c *container) claim(style lauda.ParagraphStyle) *paragraph {
	node := c.placeholder
	c.placeholder = nil
	// What comes after the blocks already added goes after this one too.
	if c.anchor != nil && c.anchor.After {
		c.anchor.Node = node
	}
	p := &paragraph{builder: c.builder, node: node,
		base: childNamed(childNamed(node, "pPr"), "rPr")}
	// A named style says how the text looks.
	if style.Style != "" && p.base != nil {
		p.base.Remove()
		p.base = nil
	}
	if !document.Unstyled(style) {
		if err := p.SetStyle(style); err != nil {
			c.doc.core.Fail(err)
		}
	}
	c.doc.core.Changed(c.part)
	return p
}

// onlyProperties reports a paragraph with nothing written in it.
func onlyProperties(paragraph *xmltree.Node) bool {
	return !slices.ContainsFunc(paragraph.Children(), func(child *xmltree.Node) bool {
		return child.Kind() == xmltree.ElementKind && word(child) != "pPr"
	})
}
