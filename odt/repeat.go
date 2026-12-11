package odt

// What an .odt needs to repeat a table row or a block.

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/document"
	"github.com/gtcesar/lauda/internal/xmltree"
)

// RepeatRow repeats the table row that holds a mark. See lauda.Editor.
func (d *Document) RepeatRow(mark string, times int, fill func(i int, item lauda.Fragment) error) (int, error) {
	// Fail before touching anything if content cannot be created here.
	if _, err := d.builder(contentName); err != nil {
		return 0, err
	}
	return d.core.RepeatRow(repeater{d}, nil, mark, times, fill)
}

// RepeatBlock repeats what is between ${name} and ${/name}. See lauda.Editor.
func (d *Document) RepeatBlock(name string, times int, fill func(i int, item lauda.Fragment) error) (int, error) {
	if _, err := d.builder(contentName); err != nil {
		return 0, err
	}
	return d.core.RepeatBlock(repeater{d}, nil, name, times, fill)
}

type repeater struct{ doc *Document }

func (r repeater) SetImageIn(scope *document.Scope, name string, data []byte, style []lauda.ImageStyle) (int, error) {
	return r.doc.setImage(scope, name, data, style)
}

func (r repeater) SetBlockIn(scope *document.Scope, name string, build func(lauda.Container)) (int, error) {
	return r.doc.setBlock(scope, name, build)
}

func (r repeater) SetInlineIn(scope *document.Scope, name string, build func(lauda.Paragraph)) (int, error) {
	return r.doc.core.SetInline(inliner{r.doc}, scope, name, build)
}

func (repeater) IsRow(node *xmltree.Node) bool { return node.Is("table:table-row") }

// tableRows lists the rows of a table, not those of the tables inside it.
func tableRows(table *xmltree.Node) []*xmltree.Node {
	var rows []*xmltree.Node
	table.Walk(func(node *xmltree.Node) bool {
		if node != table && node.Is("table:table") {
			return false
		}
		if node.Is("table:table-row") {
			rows = append(rows, node)
			return false
		}
		return true
	})
	return rows
}

// tableOf is the table a node is in, or nil.
func tableOf(node *xmltree.Node) *xmltree.Node {
	for node != nil && !node.Is("table:table") {
		node = node.Parent()
	}
	return node
}

// number reads a numeric attribute; zero if there is none.
func number(node *xmltree.Node, name string) int {
	value, _ := node.Attr(name)
	n, _ := strconv.Atoi(value)
	return n
}

// spannedRows is the largest number of rows a cell of the row covers.
func spannedRows(row *xmltree.Node) int {
	most := 1
	for _, cell := range row.Children() {
		most = max(most, number(cell, "table:number-rows-spanned"))
	}
	return most
}

// RowGroup is the row and those a cell spanning several rows joins to it.
func (repeater) RowGroup(row *xmltree.Node) (first, last *xmltree.Node, err error) {
	rows := []*xmltree.Node{row}
	if table := tableOf(row); table != nil {
		rows = tableRows(table)
	}
	at := slices.Index(rows, row)
	if at < 0 {
		// A row inside another one, with no table between them.
		return nil, nil, fmt.Errorf("%w: row out of place in its table", lauda.ErrUnsupported)
	}
	from, to := at, at
	// reach is the last row a cell of row i covers.
	reach := func(i int) int { return min(i+spannedRows(rows[i]), len(rows)) - 1 }
	// The group grows until no cell crosses one of its limits.
	for grown := true; grown; {
		grown = false
		for i := range from {
			if reach(i) >= from {
				from, grown = i, true
				break
			}
		}
		for i := from; i <= to; i++ {
			if reach(i) > to {
				to, grown = reach(i), true
			}
		}
	}
	for _, other := range rows[from : to+1] {
		if number(other, "table:number-rows-repeated") > 1 {
			return nil, nil, fmt.Errorf("%w: row already written as repeated", lauda.ErrUnsupported)
		}
		// Header rows and groups of rows have elements of their own.
		if other.Parent() != rows[from].Parent() {
			return nil, nil, fmt.Errorf("%w: rows joined by a vertical merge are kept apart", lauda.ErrUnsupported)
		}
	}
	return rows[from], rows[to], nil
}

func (r repeater) CheckRepeated(nodes []*xmltree.Node) error {
	var b *builder
	if len(nodes) > 0 {
		var err error
		if b, err = r.doc.builder(contentName); err != nil {
			return err
		}
	}
	if found := b.uncopiable(nodes); found != "" {
		return fmt.Errorf("%w: content to be repeated holds %s", lauda.ErrUnsupported, found)
	}
	return nil
}

// halves names a bookmark that starts or ends outside the nodes, or "".
func halves(nodes []*xmltree.Node) string {
	marks := map[string]int{} // starts less ends, by kind and name
	for _, root := range nodes {
		root.Walk(func(node *xmltree.Node) bool {
			switch name := textName(node); name {
			case "bookmark-start", "reference-mark-start":
				value, _ := node.Attr(node.Name().Prefix + ":name")
				marks[strings.TrimSuffix(name, "-start")+value]++
			case "bookmark-end", "reference-mark-end":
				value, _ := node.Attr(node.Name().Prefix + ":name")
				marks[strings.TrimSuffix(name, "-end")+value]--
			}
			return true
		})
	}
	for _, balance := range marks {
		if balance != 0 {
			return "part of a bookmark"
		}
	}
	return ""
}

// uncopiable names what the nodes hold that exists only once, or half of
// something, or "".
func (b *builder) uncopiable(nodes []*xmltree.Node) string {
	found := ""
	for _, root := range nodes {
		root.Walk(func(node *xmltree.Node) bool {
			name, office := textName(node), officeElement(node)
			switch {
			case name == "note":
				found = "a note"
			case office == "annotation" || office == "annotation-end":
				found = "a comment"
			case name == "change" || name == "change-start" || name == "change-end":
				found = "a tracked change"
			case (name == "p" || name == "h") && b.breakOf(node) != "":
				found = "the start of a new page style"
			}
			return true
		})
	}
	if half := halves(nodes); half != "" {
		found = half
	}
	return found
}

// isBookmark reports an element that marks a place, not one that points to it.
func isBookmark(node *xmltree.Node) bool {
	kind := textName(node)
	return strings.HasPrefix(kind, "bookmark") && kind != "bookmark-ref" ||
		strings.HasPrefix(kind, "reference-mark") && kind != "reference-ref"
}

// bookmarked reports a bookmark, or half of one, inside the node.
func bookmarked(root *xmltree.Node) bool {
	found := false
	root.Walk(func(node *xmltree.Node) bool {
		found = found || isBookmark(node)
		return !found
	})
	return found
}

func (repeater) CheckMarker(paragraph *xmltree.Node) error {
	// A list item only holds paragraphs and lists.
	if parent := paragraph.Parent(); parent != nil && parent.Is("text:list-item") {
		return fmt.Errorf("%w: block mark inside a list item", lauda.ErrUnsupported)
	}
	what := holds(paragraph)
	if what == "" && bookmarked(paragraph) {
		what = "a bookmark"
	}
	if what != "" {
		return fmt.Errorf("%w: the paragraph of a block mark also holds %s", lauda.ErrUnsupported, what)
	}
	return nil
}

// Names that must be of one object only, and the prefix of the new ones.
var named = map[string]struct{ attribute, prefix string }{
	"table:table":  {"table:name", "Table"},
	"draw:frame":   {"draw:name", "Picture"},
	"text:section": {"text:name", "Section"},
}

func (r repeater) Renew(_ string, nodes []*xmltree.Node) error {
	var gone []*xmltree.Node
	for _, root := range nodes {
		root.Walk(func(node *xmltree.Node) bool {
			node.RemoveAttr("xml:id")
			node.RemoveAttr("draw:id")
			for element, name := range named {
				if _, ok := node.Attr(name.attribute); ok && node.Is(element) {
					node.SetAttr(name.attribute, r.doc.newName(name.prefix))
				}
			}
			// A bookmark marks one place: the one of the first copy.
			if isBookmark(node) {
				gone = append(gone, node)
			}
			return true
		})
	}
	for _, node := range gone {
		node.Remove()
	}
	return nil
}

func (r repeater) RemoveMarker(part string, paragraph *xmltree.Node) error {
	b, err := r.doc.builder(part)
	if err != nil {
		return err
	}
	// A paragraph that starts a page or a section stays, empty.
	if b.breakOf(paragraph) != "" || b.breaksBefore(paragraph) {
		for _, child := range paragraph.Children() {
			child.Remove()
		}
		return nil
	}
	paragraph.Remove()
	return nil
}

// Discard has nothing to do: notes and comments are written in place.
func (repeater) Discard(string, *xmltree.Node) error { return nil }

// Separate has nothing to do: two tables that touch stay two.
func (repeater) Separate(string, *xmltree.Node) error { return nil }

// Tidy removes a table left without rows.
func (repeater) Tidy(_ string, parent *xmltree.Node) error {
	// Only after rows were removed: a cell is inside a table too.
	holdsRows := parent.Is("table:table") || parent.Is("table:table-header-rows") ||
		parent.Is("table:table-rows") || parent.Is("table:table-row-group")
	table := tableOf(parent)
	if !holdsRows || table == nil || table.Parent() == nil {
		return nil
	}
	// Groups of rows cannot stay empty either.
	for node := parent; node != table; {
		up := node.Parent()
		if len(tableRows(node)) == 0 {
			node.Remove()
		}
		node = up
	}
	if len(tableRows(table)) == 0 {
		table.Remove()
	}
	return nil
}
