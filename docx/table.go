package docx

// Tables. In Word a column merge removes the covered cells, but a row merge
// keeps them, marked as continuation. This file adds those cells by itself.

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/document"
	"github.com/gtcesar/lauda/internal/xmltree"
)

// span is a cell from a row above that still covers the rows below it.
type span struct {
	rows    int // rows still to cover
	columns int
	width   lauda.Length

	style lauda.CellStyle // the covered cells look like the one that covers them
	in    []*xmltree.Node // the rows the merge is in so far
}

type table struct {
	*builder
	node, grid *xmltree.Node
	pending    map[int]span // by starting column
	body       bool         // an ordinary row was already added
	existing   bool         // found in the document: rows follow the last one
	// Columns whose width is a share of a merged cell, until a cell of their own
	// says it.
	shared map[int]bool
}

// AddTable appends a table. It needs at least one row with one cell.
func (c *container) AddTable(style ...lauda.TableStyle) lauda.Table {
	s := first(style)
	if err := document.CheckTableStyle(s); err != nil {
		c.doc.core.Fail(err)
	}
	node, props := c.el("tbl"), c.el("tblPr")
	if s.Style != "" {
		if id, err := c.doc.tableStyle(s.Style); err != nil {
			c.doc.core.Fail(err)
		} else {
			props.Append(c.el("tblStyle", "val", id))
		}
	}

	if s.Width > 0 {
		props.Append(c.el("tblW", "w", twips(s.Width), "type", "dxa"))
	} else {
		props.Append(c.el("tblW", "w", "0", "type", "auto"))
	}
	if value, ok := alignments[s.Align]; ok && s.Align != lauda.AlignJustify {
		props.Append(c.el("jc", "val", value))
	}
	if s.Borders {
		borders := c.el("tblBorders")
		for _, side := range []string{"top", "left", "bottom", "right", "insideH", "insideV"} {
			borders.Append(c.el(side, "val", "single", "sz", "4", "space", "0", "color", "auto"))
		}
		props.Append(borders)
	}
	if s.FixedLayout {
		props.Append(c.el("tblLayout", "type", "fixed"))
	}
	// The inner margin of the cells is the default of Word. A new document has no
	// table style to give it, and without one the text touches the borders.
	if s.Style == "" {
		margins := c.el("tblCellMar")
		for _, side := range []string{"left", "right"} {
			margins.Append(c.el(side, "w", "108", "type", "dxa"))
		}
		props.Append(margins)
	} else {
		// Which of the special formats of the style show: first row and column.
		props.Append(c.el("tblLook", "val", "04A0", "firstRow", "1", "lastRow", "0",
			"firstColumn", "1", "lastColumn", "0", "noHBand", "0", "noVBand", "1"))
	}

	grid := c.el("tblGrid")
	node.Append(props, grid)
	c.add(node)
	c.doc.core.Check(func() error {
		if node.Parent() == nil || c.doc.core.Stale(node) {
			return nil // removed since
		}
		return document.CheckTable(node, "tr", "tc")
	})
	return &table{builder: c.builder, node: node, grid: grid, pending: map[int]span{}, shared: map[int]bool{}}
}

type row struct {
	*builder
	table    *table
	node     *xmltree.Node
	column   int          // where the next cell goes
	covered  map[int]span // columns taken by cells from above
	existing bool         // found in the document: no new cells yet
}

// AddRow appends a row.
func (t *table) AddRow(style ...lauda.RowStyle) lauda.Row {
	t.doc.core.Writing(t.node)
	s := first(style)
	if err := document.CheckRow(s); err != nil {
		t.doc.core.Fail(err)
	}
	if t.existing {
		return t.newRow(s)
	}
	// Only the first rows of a table can repeat on every page.
	if s.Header && t.body {
		t.doc.core.Fail(fmt.Errorf("%w: a header row after the others", lauda.ErrUnsupported))
		s.Header = false
	}
	t.body = t.body || !s.Header
	node, props := t.el("tr"), t.el("trPr")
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
	t.node.Append(node)
	t.doc.core.Changed(t.part)

	r := &row{builder: t.builder, table: t, node: node, covered: map[int]span{}}
	for column, s := range t.pending {
		// A merge whose rows were all removed has ended.
		if !slices.ContainsFunc(s.in, func(row *xmltree.Node) bool { return !t.doc.core.Stale(row) }) {
			delete(t.pending, column)
			continue
		}
		s.in = append(s.in, node)
		r.covered[column] = s
		if s.rows--; s.rows == 0 {
			delete(t.pending, column)
		} else {
			t.pending[column] = s
		}
	}
	r.skipCovered()
	return r
}

// skipCovered writes the continuation cells found at the current position.
func (r *row) skipCovered() {
	for {
		s, ok := r.covered[r.column]
		if !ok {
			return
		}
		cell := r.cell(s.width, s.columns, "continue", s.style)
		cell.Append(r.el("p"))
		r.column += s.columns
	}
}

// cell builds a w:tc with its properties and appends it to the row.
func (r *row) cell(width lauda.Length, columns int, merge string, s lauda.CellStyle) *xmltree.Node {
	node, props := r.el("tc"), r.el("tcPr")
	if width > 0 {
		props.Append(r.el("tcW", "w", twips(width), "type", "dxa"))
	} else {
		props.Append(r.el("tcW", "w", "0", "type", "auto"))
	}
	if columns > 1 {
		props.Append(r.el("gridSpan", "val", strconv.Itoa(columns)))
	}
	if merge != "" {
		props.Append(r.el("vMerge", "val", merge))
	}
	borders := r.el("tcBorders")
	for i, side := range []lauda.Border{s.Borders.Top, s.Borders.Left, s.Borders.Bottom, s.Borders.Right} {
		if line := r.border(borderOrder[i], side, "0"); line != nil {
			borders.Append(line)
		}
	}
	appendIfFilled(props, borders)
	if s.Background != "" {
		if color, ok := r.color(s.Background); ok {
			props.Append(r.el("shd", "val", "clear", "color", "auto", "fill", color))
		}
	}
	if m := s.Margins; m != nil {
		margins := r.el("tcMar")
		for i, length := range []lauda.Length{m.Top, m.Left, m.Bottom, m.Right} {
			margins.Append(r.el(borderOrder[i], "w", twips(max(length, 0)), "type", "dxa"))
		}
		props.Append(margins)
	}
	if value, ok := directions[s.Direction]; ok {
		props.Append(r.el("textDirection", "val", value))
	}
	vertical := map[lauda.VAlign]string{lauda.VAlignTop: "top", lauda.VAlignMiddle: "center", lauda.VAlignBottom: "bottom"}
	if value, ok := vertical[s.VAlign]; ok {
		props.Append(r.el("vAlign", "val", value))
	}
	node.Append(props)
	r.node.Append(node)
	return node
}

// AddCell appends a cell to the row.
func (r *row) AddCell(width lauda.Length, style ...lauda.CellStyle) lauda.Cell {
	r.doc.core.Writing(r.node)
	if r.existing {
		r.doc.core.Fail(fmt.Errorf("%w: new cell in a row of the document", lauda.ErrUnsupported))
		return &container{builder: r.builder, parent: r.el("tc"), cell: true}
	}
	s := first(style)
	if width < 0 {
		r.doc.core.Fail(fmt.Errorf("%w: negative cell width", lauda.ErrInvalidStyle))
		width = 0
	}
	columns := max(s.ColSpan, 1)
	if err := document.CheckCell(s); err != nil {
		r.doc.core.Fail(err)
		s = lauda.CellStyle{ColSpan: s.ColSpan, RowSpan: s.RowSpan}
	}
	for start, above := range r.covered {
		if start < r.column+columns && start+above.columns > r.column {
			r.doc.core.Fail(fmt.Errorf("%w: cells that overlap", lauda.ErrInvalidStyle))
		}
	}
	merge := ""
	if s.RowSpan > 1 {
		merge = "restart"
		r.table.pending[r.column] = span{rows: s.RowSpan - 1, columns: columns, width: width, style: s, in: []*xmltree.Node{r.node}}
	}
	node := r.cell(width, columns, merge, s)
	placeholder := r.el("p")
	node.Append(placeholder)
	r.table.growGrid(r.column+columns, columns, width)
	r.column += columns
	r.skipCovered()
	r.doc.core.Changed(r.part)
	return &container{builder: r.builder, parent: node, cell: true, placeholder: placeholder}
}

// growGrid keeps one w:gridCol for every column the table has.
func (t *table) growGrid(total, columns int, width lauda.Length) {
	for len(t.grid.Children()) < total {
		column := t.el("gridCol")
		if width > 0 {
			column.SetAttr(t.prefix+"w", twips(width/lauda.Length(columns)))
		}
		if columns > 1 {
			t.shared[len(t.grid.Children())] = true
		}
		t.grid.Append(column)
	}
	if columns == 1 && width > 0 && t.shared[total-1] {
		t.grid.Children()[total-1].SetAttr(t.prefix+"w", twips(width))
		delete(t.shared, total-1)
	}
}

var directions = map[lauda.TextDirection]string{lauda.TextBottomToTop: "btLr", lauda.TextTopToBottom: "tbRl"}

// height writes the height of a row.
func (b *builder) height(s lauda.RowStyle) *xmltree.Node {
	node := b.el("trHeight", "val", twips(s.Height))
	rule := "atLeast"
	if s.ExactHeight {
		rule = "exact"
	}
	node.SetAttr(b.prefix+"hRule", rule)
	return node
}

// tableStyle returns the id of a table style, found by id or by name.
func (d *Document) tableStyle(name string) (string, error) {
	missing := fmt.Errorf("%w: table style %q", lauda.ErrUnknownStyle, name)
	part, err := d.stylesPart(false)
	if err != nil || part == "" {
		return "", cmp.Or(err, missing)
	}
	tree, err := d.core.Tree(part)
	if err != nil {
		return "", err
	}
	byName := ""
	for _, node := range tree.Root().Children() {
		if word(node) != "style" || attribute(node, "type") != "table" {
			continue
		}
		id := attribute(node, "styleId")
		if id == name {
			return id, nil
		}
		if strings.EqualFold(attribute(childNamed(node, "name"), "val"), name) {
			byName = id
		}
	}
	if byName == "" {
		return "", missing
	}
	return byName, nil
}
