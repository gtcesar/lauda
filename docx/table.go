package docx

// Tables. In Word a column merge removes the covered cells, but a row merge
// keeps them, marked as continuation. This file adds those cells by itself.

import (
	"fmt"
	"strconv"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/document"
	"github.com/gtcesar/lauda/internal/xmltree"
)

// span is a cell from a row above that still covers the rows below it.
type span struct {
	rows    int // rows still to cover
	columns int
	width   lauda.Length

	background string
}

type table struct {
	*builder
	node, grid *xmltree.Node
	pending    map[int]span // by starting column
	existing   bool         // found in the document: no new rows yet
}

// AddTable appends a table. It needs at least one row with one cell.
func (c *container) AddTable(style ...lauda.TableStyle) lauda.Table {
	s := first(style)
	node, props := c.el("tbl"), c.el("tblPr")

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
	// The inner margin of the cells is the default of Word. A new document has no
	// table style to give it, and without one the text touches the borders.
	margins := c.el("tblCellMar")
	for _, side := range []string{"left", "right"} {
		margins.Append(c.el(side, "w", "108", "type", "dxa"))
	}
	props.Append(margins)

	grid := c.el("tblGrid")
	node.Append(props, grid)
	c.add(node)
	c.doc.core.Check(func() error {
		if node.Parent() == nil {
			return nil // removed since
		}
		return document.CheckTable(node, "tr", "tc")
	})
	return &table{builder: c.builder, node: node, grid: grid, pending: map[int]span{}}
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
	if t.existing {
		t.doc.core.Fail(fmt.Errorf("%w: new row in a table of the document", lauda.ErrUnsupported))
		// A table that is nowhere takes the calls that follow.
		lost := &table{builder: t.builder, node: t.el("tbl"), grid: t.el("tblGrid"), pending: map[int]span{}}
		return lost.AddRow(style...)
	}
	s := first(style)
	node, props := t.el("tr"), t.el("trPr")
	if s.NoSplit {
		props.Append(t.el("cantSplit"))
	}
	if s.Height > 0 {
		props.Append(t.el("trHeight", "val", twips(s.Height)))
	}
	if s.Header {
		props.Append(t.el("tblHeader"))
	}
	appendIfFilled(node, props)
	t.node.Append(node)
	t.doc.core.Changed(t.part)

	r := &row{builder: t.builder, table: t, node: node, covered: map[int]span{}}
	for column, s := range t.pending {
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
		cell := r.cell(s.width, s.columns, "continue", lauda.CellStyle{Background: s.background})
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
	if s.Background != "" {
		if color, ok := r.color(s.Background); ok {
			props.Append(r.el("shd", "val", "clear", "color", "auto", "fill", color))
		}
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
	columns := max(s.ColSpan, 1)
	if err := document.CheckSpans(s); err != nil {
		r.doc.core.Fail(err)
	}
	for start, above := range r.covered {
		if start < r.column+columns && start+above.columns > r.column {
			r.doc.core.Fail(fmt.Errorf("%w: cells that overlap", lauda.ErrInvalidStyle))
		}
	}
	merge := ""
	if s.RowSpan > 1 {
		merge = "restart"
		r.table.pending[r.column] = span{rows: s.RowSpan - 1, columns: columns, width: width, background: s.Background}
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
		t.grid.Append(column)
	}
}
