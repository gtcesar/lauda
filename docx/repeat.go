package docx

// What a .docx needs to repeat a table row or a block.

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
	if _, _, err := d.builder(d.mainPart); err != nil {
		return 0, err
	}
	return d.core.RepeatRow(repeater{d}, nil, mark, times, fill)
}

// RepeatBlock repeats what is between ${name} and ${/name}. See lauda.Editor.
func (d *Document) RepeatBlock(name string, times int, fill func(i int, item lauda.Fragment) error) (int, error) {
	if _, _, err := d.builder(d.mainPart); err != nil {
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

func (repeater) IsRow(node *xmltree.Node) bool { return word(node) == "tr" }

// merged returns the grid columns of a row where a vertical merge starts and
// where one goes on.
func merged(row *xmltree.Node) (starts, goesOn map[int]bool) {
	starts, goesOn = map[int]bool{}, map[int]bool{}
	column := number(childNamed(childNamed(row, "trPr"), "gridBefore"), "val")
	var visit func(node *xmltree.Node)
	visit = func(node *xmltree.Node) {
		for _, child := range node.Children() {
			switch word(child) {
			case "tc":
				props := childNamed(child, "tcPr")
				if merge := childNamed(props, "vMerge"); merge != nil {
					if attribute(merge, "val") == "restart" {
						starts[column] = true
					} else {
						goesOn[column] = true
					}
				}
				column += max(number(childNamed(props, "gridSpan"), "val"), 1)
			case "sdt", "sdtContent", "customXml": // wrappers around cells
				visit(child)
			}
		}
	}
	visit(row)
	return starts, goesOn
}

// tableRows lists the rows of a table, not those of the tables inside it.
func tableRows(table *xmltree.Node) []*xmltree.Node {
	var rows []*xmltree.Node
	table.Walk(func(node *xmltree.Node) bool {
		if node != table && word(node) == "tbl" {
			return false
		}
		if word(node) == "tr" {
			rows = append(rows, node)
			return false
		}
		return true
	})
	return rows
}

// RowGroup is the row and those a vertical merge joins to it.
func (repeater) RowGroup(row *xmltree.Node) (first, last *xmltree.Node, err error) {
	table := row.Parent()
	for table != nil && word(table) != "tbl" {
		table = table.Parent()
	}
	if table == nil {
		return row, row, nil
	}
	rows := tableRows(table)
	at := slices.Index(rows, row)
	if at < 0 {
		// A row inside another one, with no table between them.
		return nil, nil, fmt.Errorf("%w: row out of place in its table", lauda.ErrUnsupported)
	}
	from, to := at, at
	for from > 0 && joined(rows[from-1], rows[from]) {
		from--
	}
	for to+1 < len(rows) && joined(rows[to], rows[to+1]) {
		to++
	}
	if _, goesOn := merged(rows[from]); len(goesOn) > 0 {
		return nil, nil, fmt.Errorf("%w: vertical merge without a first cell", lauda.ErrUnsupported)
	}
	for _, other := range rows[from : to+1] {
		// A content control around some rows, for one, keeps them apart.
		if other.Parent() != rows[from].Parent() {
			return nil, nil, fmt.Errorf("%w: rows joined by a vertical merge are kept apart", lauda.ErrUnsupported)
		}
		if isHeader(other) != isHeader(rows[from]) {
			return nil, nil, fmt.Errorf("%w: a vertical merge joins header rows to others", lauda.ErrUnsupported)
		}
	}
	return rows[from], rows[to], nil
}

// joined reports whether a vertical merge goes from one row to the next.
func joined(above, below *xmltree.Node) bool {
	starts, goesOn := merged(above)
	_, next := merged(below)
	for column := range next {
		if starts[column] || goesOn[column] {
			return true
		}
	}
	return false
}

// isHeader reports a row repeated at the top of every page.
func isHeader(row *xmltree.Node) bool {
	header := childNamed(childNamed(row, "trPr"), "tblHeader")
	if header == nil {
		return false
	}
	switch attribute(header, "val") {
	case "0", "false", "off":
		return false
	}
	return true
}

// Elements that a copy would repeat but that must exist only once.
var notCopied = map[string]string{
	"footnoteReference": "a note", "endnoteReference": "a note",
	"commentRangeStart": "a comment", "commentRangeEnd": "a comment", "commentReference": "a comment",
	"ins": "a tracked change", "del": "a tracked change", "moveFrom": "a tracked change", "moveTo": "a tracked change",
	"cellIns": "a tracked change", "cellDel": "a tracked change", "cellMerge": "a tracked change",
	"sectPr": "the end of a section",
}

func (repeater) CheckRepeated(nodes []*xmltree.Node) error {
	if found := uncopiable(nodes); found != "" {
		return fmt.Errorf("%w: content to be repeated holds %s", lauda.ErrUnsupported, found)
	}
	return nil
}

// uncopiable names what the nodes hold that exists only once, or half of
// something, or "".
func uncopiable(nodes []*xmltree.Node) string {
	found := ""
	fields := 0
	bookmarks := map[string]int{} // starts less ends, by id
	for _, root := range nodes {
		root.Walk(func(node *xmltree.Node) bool {
			switch name := word(node); {
			case notCopied[name] != "":
				found = notCopied[name]
			case strings.HasSuffix(name, "Change"):
				found = "a tracked change"
			case name == "fldChar":
				switch attribute(node, "fldCharType") {
				case "begin":
					fields++
				case "end":
					if fields--; fields < 0 {
						found = "part of a field"
					}
				}
			case name == "bookmarkStart":
				bookmarks[attribute(node, "id")]++
			case name == "bookmarkEnd":
				bookmarks[attribute(node, "id")]--
			}
			return true
		})
	}
	if fields != 0 {
		found = "part of a field"
	}
	for _, balance := range bookmarks {
		if balance != 0 {
			found = "part of a bookmark"
		}
	}
	return found
}

// bookmarked reports a bookmark, or half of one, that something can point to.
// The one Word keeps where the cursor was does not count.
func bookmarked(root *xmltree.Node) bool {
	cursor := map[string]bool{} // ids of the ones that do not count
	found := false
	root.Walk(func(node *xmltree.Node) bool {
		switch word(node) {
		case "bookmarkStart":
			if attribute(node, "name") == "_GoBack" {
				cursor[attribute(node, "id")] = true
			} else {
				found = true
			}
		case "bookmarkEnd":
			found = found || !cursor[attribute(node, "id")]
		}
		return !found
	})
	return found
}

func (repeater) CheckMarker(paragraph *xmltree.Node) error {
	what := holds(paragraph)
	if what == "" && bookmarked(paragraph) {
		what = "a bookmark"
	}
	if props := childNamed(paragraph, "pPr"); props != nil && childNamed(props, "sectPr") != nil {
		what = "the end of a section"
	}
	if what != "" {
		return fmt.Errorf("%w: the paragraph of a block mark also holds %s", lauda.ErrUnsupported, what)
	}
	return nil
}

// Attributes that identify one paragraph, row or drawing.
var identifiers = map[string]bool{"paraId": true, "textId": true, "anchorId": true, "editId": true}

func (r repeater) Renew(_ string, nodes []*xmltree.Node) error {
	var drawings, gone []*xmltree.Node
	for _, root := range nodes {
		root.Walk(func(node *xmltree.Node) bool {
			for _, a := range slices.Clone(node.Attrs()) {
				if a.Name.Prefix != "" && identifiers[a.Name.Local] {
					node.RemoveAttr(a.Name.String())
				}
			}
			switch {
			case word(node) == "bookmarkStart" || word(node) == "bookmarkEnd":
				gone = append(gone, node) // a name marks one place: the first copy
			case word(node) == "id" && node.Parent() != nil && word(node.Parent()) == "sdtPr":
				gone = append(gone, node) // optional, and unique in a document
			case node.Name().Local == "docPr":
				drawings = append(drawings, node)
			}
			return true
		})
	}
	for _, node := range gone {
		node.Remove()
	}
	for _, node := range drawings {
		id, err := r.doc.nextDrawingID()
		if err != nil {
			return err
		}
		node.SetAttr("id", strconv.Itoa(id))
	}
	return nil
}

// Discard removes the notes and comments written for a copy that is given up.
func (r repeater) Discard(part string, node *xmltree.Node) error {
	return inliner{r.doc}.Discard(part, node)
}

func (r repeater) RemoveMarker(part string, paragraph *xmltree.Node) error {
	b, _, err := r.doc.builder(part)
	if err != nil {
		return err
	}
	keepPageBreak(b, paragraph)
	paragraph.Remove()
	return nil
}

// Separate puts a paragraph between two tables that came to touch: they would
// be read as one.
func (r repeater) Separate(part string, at *xmltree.Node) error {
	parent := at.Parent()
	if parent == nil {
		return nil
	}
	siblings := parent.Children()
	place := slices.Index(siblings, at)
	// table reports whether the first block found going one way is a table.
	table := func(step int) bool {
		for i := place + step; i >= 0 && i < len(siblings); i += step {
			switch name := word(siblings[i]); {
			case siblings[i].Kind() != xmltree.ElementKind:
			case name == "bookmarkStart" || name == "bookmarkEnd" || name == "proofErr":
			default:
				return name == "tbl"
			}
		}
		return false
	}
	if !table(-1) || !table(1) {
		return nil
	}
	b, _, err := r.doc.builder(part)
	if err != nil {
		return err
	}
	at.InsertBefore(b.el("p"))
	return nil
}

// Tidy removes a table left without rows, and gives a cell, header or text box
// the paragraph it must end with.
func (r repeater) Tidy(part string, parent *xmltree.Node) error {
	b, _, err := r.doc.builder(part)
	if err != nil {
		return err
	}
	for table := parent; table != nil; table = table.Parent() {
		if word(table) != "tbl" {
			continue
		}
		if len(tableRows(table)) == 0 && table.Parent() != nil {
			parent = table.Parent()
			table.Remove()
		}
		break
	}
	switch word(parent) {
	case "tc", "hdr", "ftr", "txbxContent", "footnote", "endnote", "comment":
	default:
		return nil
	}
	children := parent.Children()
	for _, child := range slices.Backward(children) {
		if child.Kind() == xmltree.ElementKind {
			if word(child) == "p" {
				return nil
			}
			break
		}
	}
	parent.Append(b.el("p"))
	return nil
}
