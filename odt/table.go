package odt

// Tables. A merged cell says how many columns and rows it spans, and the places
// it covers hold a table:covered-table-cell.

import (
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
	in      []*xmltree.Node // the rows the merge is in so far
}

type table struct {
	*builder
	node       *xmltree.Node
	borders    bool
	columns    int
	headerRows *xmltree.Node  // table:table-header-rows, while it can still grow
	body       bool           // an ordinary row was already added
	existing   bool           // found in the document: rows follow the last one
	pending    map[int]span   // by starting column
	widths     []lauda.Length // of each column; zero if not said
	// Columns whose width is a share of a merged cell, until a cell of their own
	// says it.
	shared map[int]bool
}

// AddTable appends a table. It needs at least one row with one cell.
func (c *container) AddTable(style ...lauda.TableStyle) lauda.Table {
	s := document.First(style)
	if err := document.CheckTableStyle(s); err != nil {
		c.doc.core.Fail(err)
	}
	if s.Style != "" {
		c.doc.core.Fail(fmt.Errorf("%w: table styles in a .odt", lauda.ErrUnsupported))
	}
	node := c.el("table:table", "table:name", c.doc.newName("Table"))
	// "collapsing": two cells that touch share one line, as in a .docx.
	props := c.el("style:table-properties", "table:border-model", "collapsing")
	if s.Width > 0 {
		align := "left"
		switch s.Align {
		case lauda.AlignCenter:
			align = "center"
		case lauda.AlignRight:
			align = "right"
		}
		props.SetAttr("style:width", centimetres(s.Width))
		props.SetAttr("table:align", align)
	}
	node.SetAttr("table:style-name", c.auto("table", "", []*xmltree.Node{props}))
	c.add(node)
	c.doc.core.Check(func() error {
		if node.Parent() == nil || c.doc.core.Stale(node) {
			return nil // removed since
		}
		return document.CheckTable(node, "table-row", "table-cell", "covered-table-cell")
	})
	t := &table{builder: c.builder, node: node, borders: s.Borders, pending: map[int]span{}, shared: map[int]bool{}}
	// Without a width of its own the table is as wide as its columns, as in a
	// .docx. They are only known when saving.
	if s.Width <= 0 {
		c.doc.core.BeforeSave(func() { t.fit(s.Align) })
	}
	return t
}

// fit writes the width and the place of a table. With a column of no width the
// sum says nothing, and the table keeps filling the page.
func (t *table) fit(align lauda.Align) {
	if t.node.Parent() == nil {
		return
	}
	value := "left"
	switch align {
	case lauda.AlignCenter:
		value = "center"
	case lauda.AlignRight:
		value = "right"
	}
	var width lauda.Length
	for _, column := range t.widths {
		width += column
	}
	sized := width > 0 && !slices.Contains(t.widths, 0)
	if !sized && value == "left" {
		return
	}
	// The rest of the style stays: the start of a section is kept there.
	props := t.el("style:table-properties")
	var attrs []string
	if current := t.styleOf(t.node); current != nil {
		if old := childElement(current, "style:table-properties"); old != nil {
			props = old.Clone()
		}
		for _, a := range current.Attrs() {
			if name := a.Name.String(); name != "style:name" && name != "style:family" {
				attrs = append(attrs, name, strings.Clone(a.Value))
			}
		}
	}
	props.SetAttr("table:align", value)
	if sized {
		props.SetAttr("style:width", centimetres(width))
	}
	t.node.SetAttr("table:style-name", t.auto("table", "", []*xmltree.Node{props}, attrs...))
	t.doc.core.Changed(t.part)
}

type row struct {
	*builder
	table    *table
	node     *xmltree.Node
	column   int
	covered  map[int]span
	existing bool // found in the document: no new cells yet
}

// AddRow appends a row.
func (t *table) AddRow(style ...lauda.RowStyle) lauda.Row {
	t.doc.core.Writing(t.node)
	s := document.First(style)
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
	node := t.el("table:table-row")
	props := t.el("style:table-row-properties")
	rowHeight(props, s)
	if s.NoSplit {
		props.SetAttr("fo:keep-together", "always")
	}
	if len(props.Attrs()) > 0 {
		node.SetAttr("table:style-name", t.auto("table-row", "", []*xmltree.Node{props}))
	}
	if s.Header {
		if t.headerRows == nil {
			t.headerRows = t.el("table:table-header-rows")
			t.node.Append(t.headerRows)
		}
		t.headerRows.Append(node)
	} else {
		t.body = true
		t.node.Append(node)
	}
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

// cover marks places taken by a merged cell.
func (r *row) cover(count int) {
	for range count {
		r.node.Append(r.el("table:covered-table-cell"))
	}
}

// skipCovered fills the places taken by cells from the rows above.
func (r *row) skipCovered() {
	for {
		s, ok := r.covered[r.column]
		if !ok {
			return
		}
		r.cover(s.columns)
		r.column += s.columns
	}
}

// AddCell appends a cell to the row.
func (r *row) AddCell(width lauda.Length, style ...lauda.CellStyle) lauda.Cell {
	r.doc.core.Writing(r.node)
	if r.existing {
		r.doc.core.Fail(fmt.Errorf("%w: new cell in a row of the document", lauda.ErrUnsupported))
		return &container{builder: r.builder, parent: r.el("table:table-cell")}
	}
	s := document.First(style)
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
	node := r.el("table:table-cell", "office:value-type", "string")

	props := r.cellProperties(s, r.table.borders)
	if s.Background != "" {
		if color, ok := r.color(s.Background); ok {
			props.SetAttr("fo:background-color", color)
		}
	}
	vertical := map[lauda.VAlign]string{lauda.VAlignTop: "top", lauda.VAlignMiddle: "middle", lauda.VAlignBottom: "bottom"}
	if value, ok := vertical[s.VAlign]; ok {
		props.SetAttr("style:vertical-align", value)
	}
	if value, ok := directions[s.Direction]; ok {
		props.SetAttr("style:writing-mode", value)
	}
	if s.Direction == lauda.TextBottomToTop {
		// LibreOffice only knows this one by the name of its own extension,
		// which is what it writes.
		if _, declared := r.root.Attr("xmlns:loext"); !declared {
			r.root.SetAttr("xmlns:loext", "urn:org:documentfoundation:names:experimental:office:xmlns:loext:1.0")
		}
		props.SetAttr("loext:writing-mode", "bt-lr")
	}
	node.SetAttr("table:style-name", r.auto("table-cell", "", []*xmltree.Node{props}))

	if columns > 1 {
		node.SetAttr("table:number-columns-spanned", strconv.Itoa(columns))
	}
	if s.RowSpan > 1 {
		node.SetAttr("table:number-rows-spanned", strconv.Itoa(s.RowSpan))
		r.table.pending[r.column] = span{rows: s.RowSpan - 1, columns: columns, in: []*xmltree.Node{r.node}}
	}
	placeholder := r.el("text:p")
	node.Append(placeholder)
	r.node.Append(node)
	r.cover(columns - 1)
	r.table.growColumns(r.column+columns, columns, width)
	r.column += columns
	r.skipCovered()
	r.doc.core.Changed(r.part)
	return &container{builder: r.builder, parent: node, placeholder: placeholder}
}

// cellProperties writes the margins and the lines of a cell. framed says the
// whole table has borders.
func (b *builder) cellProperties(s lauda.CellStyle, framed bool) *xmltree.Node {
	// The padding at the sides matches the default of Word.
	props := b.el("style:table-cell-properties", "fo:padding-left", "0.19cm", "fo:padding-right", "0.19cm")
	if m := s.Margins; m != nil {
		for i, length := range []lauda.Length{m.Top, m.Left, m.Bottom, m.Right} {
			props.SetAttr("fo:padding-"+sides[i], centimetres(length))
		}
	}
	const thin = "0.5pt solid #000000"
	own := []lauda.Border{s.Borders.Top, s.Borders.Left, s.Borders.Bottom, s.Borders.Right}
	if s.Borders == (lauda.Borders{}) {
		if framed {
			props.SetAttr("fo:border", thin)
		}
		return props
	}
	for i, border := range own {
		value := borderValue(border)
		if value == "" && framed {
			value = thin
		}
		if value != "" {
			props.SetAttr("fo:border-"+sides[i], value)
		}
	}
	return props
}

// growColumns keeps one table:table-column for every column; they come before
// the rows.
func (t *table) growColumns(total, spanned int, width lauda.Length) {
	for t.columns < total {
		column := t.el("table:table-column")
		share := max(width, 0) / lauda.Length(spanned)
		t.sizeColumn(column, share)
		if spanned > 1 {
			t.shared[t.columns] = true
		}
		document.InsertAfterAny(t.node, column, []string{"table-column"})
		t.widths = append(t.widths, share)
		t.columns++
	}
	if spanned == 1 && width > 0 && t.shared[total-1] {
		var columns []*xmltree.Node
		for _, child := range t.node.Children() {
			if child.Is("table:table-column") {
				columns = append(columns, child)
			}
		}
		t.sizeColumn(columns[total-1], width)
		t.widths[total-1] = width
		delete(t.shared, total-1)
	}
}

// sizeColumn gives a column its width, if there is one.
func (t *table) sizeColumn(column *xmltree.Node, width lauda.Length) {
	if width > 0 {
		props := t.el("style:table-column-properties", "style:column-width", centimetres(width))
		column.SetAttr("table:style-name", t.auto("table-column", "", []*xmltree.Node{props}))
	}
}

var directions = map[lauda.TextDirection]string{lauda.TextBottomToTop: "sideways-lr", lauda.TextTopToBottom: "tb-rl"}

// rowHeight writes the height of a row in its properties.
func rowHeight(props *xmltree.Node, s lauda.RowStyle) {
	if s.Height == 0 {
		return
	}
	props.RemoveAttr("style:row-height")
	props.RemoveAttr("style:min-row-height")
	if s.ExactHeight {
		props.SetAttr("style:row-height", centimetres(s.Height))
		props.SetAttr("style:use-optimal-row-height", "false")
	} else {
		props.RemoveAttr("style:use-optimal-row-height")
		props.SetAttr("style:min-row-height", centimetres(s.Height))
	}
}
