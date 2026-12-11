package odt

// Rows of a table that is already in the document: removing one and adding one
// that looks like the last.

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/document"
	"github.com/gtcesar/lauda/internal/xmltree"
)

// No table of text gets near this; a hostile file could ask for billions.
const maxColumns = 1024

func isCell(node *xmltree.Node) bool {
	return node.Is("table:table-cell") || node.Is("table:covered-table-cell")
}

// cellPositions lists the cell element of each column of a row. One written as
// repeated shows once for each column it takes.
func cellPositions(row *xmltree.Node) ([]*xmltree.Node, error) {
	var found []*xmltree.Node
	for _, child := range row.Children() {
		if !isCell(child) {
			continue
		}
		times := max(number(child, "table:number-columns-repeated"), 1)
		if times > maxColumns-len(found) {
			return nil, fmt.Errorf("%w: row of more than %d columns", lauda.ErrTooLarge, maxColumns)
		}
		for range times {
			found = append(found, child)
		}
	}
	return found, nil
}

// expand writes each repeated cell of a row on its own, so one can be changed.
// The copies lose what only one object may have.
func (r *row) expand(node *xmltree.Node) error {
	var copies []*xmltree.Node
	for _, child := range node.Children() {
		if times := number(child, "table:number-columns-repeated"); isCell(child) && times > 1 {
			child.RemoveAttr("table:number-columns-repeated")
			for range min(times, maxColumns) - 1 {
				copied := child.Clone()
				child.InsertAfter(copied)
				copies = append(copies, copied)
			}
		}
	}
	return repeater{r.doc}.Renew(r.part, copies)
}

// hidesNothing reports a cell with nothing in it but empty paragraphs.
func hidesNothing(cell *xmltree.Node) bool {
	return !slices.ContainsFunc(cell.Children(), func(child *xmltree.Node) bool {
		return child.Kind() == xmltree.ElementKind && !emptyParagraph(child)
	})
}

// origin is the cell that fills a place: itself, or a merged one.
type origin struct {
	cell   *xmltree.Node
	column int // columns from the first one of the cell
}

// originsAt tells which cell fills each column of the row of a given index.
func originsAt(rows []*xmltree.Node, at int) (map[int]origin, error) {
	found := map[int]origin{}
	for i := 0; i <= at; i++ {
		cells, err := cellPositions(rows[i])
		if err != nil {
			return nil, err
		}
		for column, cell := range cells {
			if !cell.Is("table:table-cell") || i+max(number(cell, "table:number-rows-spanned"), 1) <= at {
				continue
			}
			for n := range min(max(number(cell, "table:number-columns-spanned"), 1), maxColumns) {
				found[column+n] = origin{cell: cell, column: n}
			}
		}
	}
	return found, nil
}

// emptyLike is an empty paragraph formatted as the first one of a cell.
func (b *builder) emptyLike(cell *xmltree.Node) *xmltree.Node {
	var model *xmltree.Node
	cell.Walk(func(node *xmltree.Node) bool {
		if model == nil && isParagraph(node) {
			model = node
		}
		return model == nil && !node.Is("table:table")
	})
	p := b.el("text:p")
	if model == nil {
		return p
	}
	if name := attributeOf(model, "style-name"); name != "" {
		p.SetAttr("text:style-name", name)
	}
	target := p
	for _, name := range formattingOf(model) {
		span := b.el("text:span", "text:style-name", name)
		target.Append(span)
		target = span
	}
	return p
}

// What belongs to the value of one cell, not to how it looks.
func carriesValue(a xmltree.Attr) bool {
	return a.Name.Prefix == "office" || a.Name.String() == "table:formula" || a.Name.String() == "xml:id"
}

// inHeader reports a row among those repeated on every page.
func inHeader(table, row *xmltree.Node) bool {
	for parent := row.Parent(); parent != nil && parent != table; parent = parent.Parent() {
		if parent.Is("table:table-header-rows") {
			return true
		}
	}
	return false
}

// lastRow is the last row of a table, or nil: the last one tableRows lists,
// found from the end.
func lastRow(table *xmltree.Node) *xmltree.Node {
	for child := range table.Backward() {
		switch {
		case child.Is("table:table"): // a table inside this one has its own rows
		case child.Is("table:table-row"):
			return child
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
	node := t.el("table:table-row")
	result := &row{builder: t.builder, table: t, node: node, existing: true}
	model := lastRow(t.node)
	if model == nil {
		t.doc.core.Fail(fmt.Errorf("%w: table without a row to follow", lauda.ErrUnsupported))
		return result
	}
	if s.Header && !inHeader(t.node, model) {
		t.doc.core.Fail(fmt.Errorf("%w: a header row after the others", lauda.ErrUnsupported))
		s.Header = false
	}
	for _, a := range model.Attrs() {
		if name := a.Name.String(); name != "table:number-rows-repeated" && name != "xml:id" {
			node.SetAttr(name, a.Value)
		}
	}
	if s.Height > 0 || s.NoSplit {
		props := t.el("style:table-row-properties")
		name, _ := model.Attr("table:style-name")
		own := namedChild(childElement(t.root, "office:automatic-styles"), "style:style", name)
		if old := childElement(own, "style:table-row-properties"); old != nil {
			props = old.Clone()
		}
		rowHeight(props, s)
		if s.NoSplit {
			props.SetAttr("fo:keep-together", "always")
		}
		node.SetAttr("table:style-name", t.auto("table-row", "", []*xmltree.Node{props}))
	}

	cells, err := cellPositions(model)
	var origins map[int]origin
	if err == nil {
		// The cells of the row itself, which is all there is to read unless one
		// of its places is covered by a cell of a row above: a long table is
		// not read whole for each row added to it.
		origins, err = originsAt([]*xmltree.Node{model}, 0)
	}
	for column := range cells {
		if _, found := origins[column]; err == nil && !found && !cells[column].Is("table:table-cell") {
			rows := tableRows(t.node)
			origins, err = originsAt(rows, len(rows)-1)
			break
		}
	}
	if err != nil {
		t.doc.core.Fail(err)
		return result
	}
	for column := range cells {
		source, found := origins[column]
		if found && source.column > 0 {
			node.Append(t.el("table:covered-table-cell"))
			continue
		}
		cell := t.el("table:table-cell", "office:value-type", "string")
		if found {
			for _, a := range source.cell.Attrs() {
				switch name := a.Name.String(); {
				case carriesValue(a), name == "table:number-rows-spanned", name == "table:number-columns-repeated":
				default:
					cell.SetAttr(name, a.Value)
				}
			}
			cell.Append(t.emptyLike(source.cell))
		} else {
			cell.Append(t.el("text:p"))
		}
		node.Append(cell)
	}

	// A new row is not a header row unless asked.
	unit := model
	for parent := unit.Parent(); parent != t.node && parent.Is("table:table-header-rows") && !s.Header; parent = unit.Parent() {
		unit = parent
	}
	unit.InsertAfter(node)
	t.doc.core.Changed(t.part)
	return result
}

// Remove takes the row out of its table. See lauda.Row.
func (r *row) Remove() error {
	if err := r.attached(r.node, func(node *xmltree.Node) bool { return node.Is("table:table-row") }); err != nil {
		return err
	}
	table := tableOf(r.node)
	if table == nil {
		return fmt.Errorf("%w: row outside a table", lauda.ErrWrongFormat)
	}
	// A row may be written once for several that are alike.
	times := number(r.node, "table:number-rows-repeated")
	rows := tableRows(table)
	if len(rows) == 1 && times <= 1 {
		return r.remove(table, isTable)
	}
	at := slices.Index(rows, r.node)
	cells, err := cellPositions(r.node)
	if err != nil {
		return err
	}

	// A merged cell that starts here goes down, with its content, to the next
	// row.
	type move struct {
		cell   *xmltree.Node
		column int
	}
	var moves []move
	moving := map[*xmltree.Node]bool{}
	for column, cell := range cells {
		if times <= 1 && at+1 < len(rows) && cell.Is("table:table-cell") && number(cell, "table:number-rows-spanned") > 1 {
			if number(rows[at+1], "table:number-rows-repeated") > 1 {
				return fmt.Errorf("%w: merged cell over rows written as repeated", lauda.ErrUnsupported)
			}
			moves = append(moves, move{cell, column})
			moving[cell] = true
		}
	}
	what := ""
	var gone []*xmltree.Node // what disappears with the row
	for _, child := range r.node.Children() {
		if !moving[child] {
			gone = append(gone, child)
			if what == "" {
				what = holds(child)
			}
		}
	}
	if what == "" {
		what = r.uncopiable(gone)
	}
	if what != "" {
		return fmt.Errorf("%w: cannot remove a row that holds %s", lauda.ErrUnsupported, what)
	}
	// One of several rows written once: the others keep what it shows.
	if times > 1 {
		r.node.SetAttr("table:number-rows-repeated", strconv.Itoa(times-1))
		r.doc.core.Changed(r.part)
		return nil
	}

	// Everything is checked before anything is changed.
	if len(moves) > 0 {
		below, err := cellPositions(rows[at+1])
		if err != nil {
			return err
		}
		for _, m := range moves {
			if m.column < len(below) && !hidesNothing(below[m.column]) {
				return fmt.Errorf("%w: cannot remove a row over a merged cell that hides content", lauda.ErrUnsupported)
			}
		}
	}

	span := func(cell *xmltree.Node, rows int) {
		if rows > 1 {
			cell.SetAttr("table:number-rows-spanned", strconv.Itoa(rows))
		} else {
			cell.RemoveAttr("table:number-rows-spanned")
		}
	}
	// Cells of the rows above that cover this one cover one row less.
	for i := range at {
		for _, cell := range rows[i].Children() {
			if covered := number(cell, "table:number-rows-spanned"); cell.Is("table:table-cell") && i+covered > at {
				span(cell, covered-1)
			}
		}
	}
	if len(moves) > 0 {
		if err := r.expand(rows[at+1]); err != nil {
			return err
		}
		below, err := cellPositions(rows[at+1])
		if err != nil {
			return err
		}
		for _, m := range moves {
			if m.column < len(below) {
				span(m.cell, number(m.cell, "table:number-rows-spanned")-1)
				below[m.column].ReplaceWith(m.cell)
			}
		}
	}

	parent := r.node.Parent()
	r.node.Remove()
	r.doc.core.Removed(r.node)
	r.doc.bookmarks = nil // read again, without the ones just dropped
	r.doc.core.Changed(r.part)
	if err := r.relinkLists(r.node); err != nil {
		return err
	}
	return repeater{r.doc}.Tidy(r.part, parent)
}

// emptyParagraph reports a paragraph with nothing written in it.
func emptyParagraph(node *xmltree.Node) bool {
	empty := node.Is("text:p")
	node.Walk(func(child *xmltree.Node) bool {
		switch {
		case child == node:
		case child.Kind() == xmltree.TextKind:
			empty = empty && child.Text() == ""
		case child.Kind() == xmltree.ElementKind:
			empty = empty && child.Is("text:span")
		}
		return empty
	})
	return empty
}

// claim returns the empty paragraph of a cell to be written in, keeping its
// formatting.
func (c *container) claim(style lauda.ParagraphStyle) *paragraph {
	node := c.placeholder
	c.placeholder = nil
	var spans []string
	for next := node; ; {
		children := next.Children()
		i := slices.IndexFunc(children, func(child *xmltree.Node) bool { return child.Is("text:span") })
		if i < 0 {
			break
		}
		next = children[i]
		spans = append(spans, strings.Clone(attributeOf(next, "style-name")))
	}
	for _, child := range node.Children() {
		child.Remove()
	}
	p := &paragraph{builder: c.builder, node: node, spans: spans}
	if style.Style != "" {
		p.spans = nil // a named style says how the text looks
	}
	if !document.Unstyled(style) {
		if err := p.SetStyle(style); err != nil {
			c.doc.core.Fail(err)
		}
	}
	c.doc.core.Changed(c.part)
	return p
}
