package odt

// Tracked changes. OpenDocument keeps the text as it is now, lists the changes
// apart and marks in the text where each one happened: an inserted stretch sits
// between two marks, and deleted content is kept aside, with a single mark
// where it was. The formatting of before is not recorded.

import (
	"fmt"
	"slices"
	"strings"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/document"
	"github.com/gtcesar/lauda/internal/xmltree"
)

type revision struct {
	part     string
	region   *xmltree.Node // the text:changed-region
	detail   *xmltree.Node // text:insertion, text:deletion or text:format-change
	holder   *xmltree.Node // the text:tracked-changes
	id       string
	start    *xmltree.Node // marks in the text
	end      *xmltree.Node
	point    *xmltree.Node
	contents []*xmltree.Node // deleted blocks
	lauda.Change
}

var changeKinds = map[string]lauda.ChangeKind{
	"insertion": lauda.Insertion, "deletion": lauda.Deletion, "format-change": lauda.Formatting,
}

func attributeNamed(node *xmltree.Node, local string) string {
	for _, a := range node.Attrs() {
		if a.Name.Local == local {
			return a.Value
		}
	}
	return ""
}

// revisions reads the lists of changes and finds their marks.
func (d *Document) revisions() ([]*revision, error) {
	stories, err := dialect{d}.Stories()
	if err != nil {
		return nil, err
	}
	var all []*revision
	for _, part := range stories {
		tree, err := d.core.Tree(part)
		if err != nil {
			return nil, err
		}
		byID := map[string]*revision{}
		tree.Root().Walk(func(node *xmltree.Node) bool {
			if textName(node) != "tracked-changes" {
				return true
			}
			for _, region := range node.Children() {
				if textName(region) != "changed-region" {
					continue
				}
				r := &revision{part: part, region: region, holder: node, id: attributeNamed(region, "id")}
				for _, detail := range region.Children() {
					kind, ok := changeKinds[textName(detail)]
					if !ok {
						continue
					}
					r.detail, r.Kind = detail, kind
					for _, child := range detail.Children() {
						if officeElement(child) == "change-info" {
							r.Author = childText(child, "creator")
							r.Date = document.Date(childText(child, "date"))
						} else if child.Kind() == xmltree.ElementKind {
							r.contents = append(r.contents, child)
						}
					}
				}
				if r.detail != nil {
					byID[r.id] = r
					all = append(all, r)
				}
			}
			return false
		})
		tree.Root().Walk(func(node *xmltree.Node) bool {
			switch textName(node) {
			case "tracked-changes":
				return false
			case "change-start":
				if r := byID[attributeNamed(node, "change-id")]; r != nil {
					r.start = node
				}
			case "change-end":
				if r := byID[attributeNamed(node, "change-id")]; r != nil {
					r.end = node
				}
			case "change":
				if r := byID[attributeNamed(node, "change-id")]; r != nil {
					r.point = node
				}
			}
			return true
		})
	}
	return all, nil
}

// between returns the text from one mark to the other.
func (d *Document) between(start, end *xmltree.Node) string {
	root := start
	for root.Parent() != nil {
		root = root.Parent()
	}
	var text strings.Builder
	inside := false
	var walk func(node *xmltree.Node)
	walk = func(node *xmltree.Node) {
		switch {
		case node == start:
			inside = true
		case node == end:
			inside = false
		case node.Kind() == xmltree.TextKind:
			if inside {
				text.WriteString(collapse(node.Text()))
			}
		case officeElement(node) == "annotation" || textName(node) == "tracked-changes":
		// White space written as elements.
		case textName(node) == "s":
			if inside {
				text.WriteString(strings.Repeat(" ", min(spaces(node), maxSpaces)))
			}
		case textName(node) == "tab":
			if inside {
				text.WriteByte('\t')
			}
		case textName(node) == "line-break":
			if inside {
				text.WriteByte('\n')
			}
		default:
			if inside && (dialect{d}).IsParagraph(node) {
				text.WriteByte('\n')
			}
			for _, child := range node.Children() {
				walk(child)
			}
		}
	}
	walk(root)
	return text.String()
}

// Changes lists the tracked changes still pending.
func (d *Document) Changes() ([]lauda.Change, error) {
	stories, err := dialect{d}.Stories()
	if err != nil {
		return nil, err
	}
	for _, part := range stories {
		tree, err := d.core.Tree(part)
		if err != nil {
			return nil, err
		}
		if err := (dialect{d}).Check(tree.Root()); err != nil {
			return nil, err
		}
	}
	all, err := d.revisions()
	if err != nil {
		return nil, err
	}
	var changes []lauda.Change
	for _, r := range all {
		switch {
		case r.Kind == lauda.Deletion:
			var lines []string
			for _, content := range r.contents {
				lines = append(lines, d.paragraphsText(content))
			}
			r.Text = strings.Join(lines, "\n")
		case r.Kind == lauda.Insertion && r.start != nil && r.end != nil:
			r.Text = d.between(r.start, r.end)
		}
		changes = append(changes, r.Change)
	}
	return changes, nil
}

// AcceptChanges makes every pending change final.
func (d *Document) AcceptChanges() (int, error) {
	all, err := d.revisions()
	if err != nil {
		return 0, err
	}
	d.forget(all)
	return len(all), nil
}

// positions numbers the nodes of the tree that holds node, in reading order.
func positions(node *xmltree.Node) map[*xmltree.Node]int {
	for node.Parent() != nil {
		node = node.Parent()
	}
	order := map[*xmltree.Node]int{}
	node.Walk(func(n *xmltree.Node) bool {
		order[n] = len(order)
		return true
	})
	return order
}

type stretch struct{ start, end *xmltree.Node }

// insertions returns what has to be removed to reject the insertions: those that
// overlap, or sit one inside the other, become a single stretch.
func insertions(all []*revision) ([]stretch, error) {
	orders := map[string]map[*xmltree.Node]int{}
	byPart := map[string][]stretch{}
	var parts []string
	for _, r := range all {
		if r.Kind != lauda.Insertion {
			continue
		}
		if orders[r.part] == nil {
			orders[r.part] = positions(r.start)
			parts = append(parts, r.part)
		}
		if orders[r.part][r.end] < orders[r.part][r.start] {
			return nil, fmt.Errorf("%w: insertion %q ends before it starts", lauda.ErrUnsupported, r.id)
		}
		byPart[r.part] = append(byPart[r.part], stretch{r.start, r.end})
	}
	var merged []stretch
	for _, part := range parts {
		order, found := orders[part], byPart[part]
		slices.SortFunc(found, func(a, b stretch) int { return order[a.start] - order[b.start] })
		current := found[0]
		for _, next := range found[1:] {
			if order[next.start] > order[current.end] {
				merged = append(merged, current)
				current = next
			} else if order[next.end] > order[current.end] {
				current.end = next.end
			}
		}
		merged = append(merged, current)
	}
	return merged, nil
}

// RejectChanges undoes every pending change. A change of formatting cannot be
// undone, because the document does not record what was there before.
func (d *Document) RejectChanges() (int, error) {
	all, err := d.revisions()
	if err != nil {
		return 0, err
	}
	// Check everything before touching anything.
	for _, r := range all {
		switch r.Kind {
		case lauda.Formatting:
			return 0, fmt.Errorf("%w: rejecting a change of formatting", lauda.ErrUnsupported)
		case lauda.Insertion:
			if r.start == nil || r.end == nil {
				return 0, fmt.Errorf("%w: insertion %q lacks one of its marks", lauda.ErrUnsupported, r.id)
			}
		case lauda.Deletion:
			if r.point == nil {
				return 0, fmt.Errorf("%w: deletion %q has no mark", lauda.ErrUnsupported, r.id)
			}
			for _, content := range r.contents {
				if name := textName(content); name != "p" && name != "h" {
					return 0, fmt.Errorf("%w: restoring a deleted %s", lauda.ErrUnsupported, content.Name())
				}
			}
		}
	}
	stretches, err := insertions(all)
	if err != nil {
		return 0, err
	}
	for _, s := range stretches {
		d.removeRange(s.start, s.end)
	}
	for _, r := range all {
		if r.Kind == lauda.Deletion && r.point.Parent() != nil {
			d.reinsert(r.point, r.contents)
		}
	}
	d.forget(all)
	return len(all), nil
}

// forget removes the marks and the records of the changes.
func (d *Document) forget(all []*revision) {
	for _, r := range all {
		for _, mark := range []*xmltree.Node{r.start, r.end, r.point} {
			if mark != nil {
				mark.Remove()
			}
		}
		r.region.Remove()
		d.core.Changed(r.part)
	}
	for _, r := range all {
		// An empty list stays only while the editor is still recording, which
		// is what its presence means unless it says otherwise.
		empty := true
		for _, child := range r.holder.Children() {
			empty = empty && child.Kind() != xmltree.ElementKind
		}
		if empty && attributeNamed(r.holder, "track-changes") == "false" {
			r.holder.Remove()
		}
	}
}

// paragraphOf returns the paragraph or heading around a node, or nil.
func (d *Document) paragraphOf(node *xmltree.Node) *xmltree.Node {
	for n := node.Parent(); n != nil; n = n.Parent() {
		if (dialect{d}).IsParagraph(n) {
			return n
		}
	}
	return nil
}

// siblings returns the nodes after and before a node under the same parent.
func siblings(node *xmltree.Node) (before, after []*xmltree.Node) {
	all := node.Parent().Children()
	for i, sibling := range all {
		if sibling == node {
			return all[:i], all[i+1:]
		}
	}
	return nil, nil
}

// removeRange takes out everything between two marks and joins the paragraphs
// that held them.
func (d *Document) removeRange(start, end *xmltree.Node) {
	if start.Parent() == nil || end.Parent() == nil {
		return
	}
	around := map[*xmltree.Node]bool{}
	for n := end.Parent(); n != nil; n = n.Parent() {
		around[n] = true
	}
	first, last := d.paragraphOf(start), d.paragraphOf(end)

	// Up from the start, dropping what follows, until an element holding both.
	a := start
	for a.Parent() != nil && !around[a.Parent()] {
		_, after := siblings(a)
		for _, node := range after {
			node.Remove()
		}
		a = a.Parent()
	}
	common := a.Parent()
	if common == nil {
		return
	}
	// Up from the end, dropping what comes before, to the same element.
	b := end
	for b.Parent() != common {
		before, _ := siblings(b)
		for _, node := range before {
			node.Remove()
		}
		b = b.Parent()
	}
	_, after := siblings(a)
	for _, node := range after {
		if node == b {
			break
		}
		node.Remove()
	}
	if first != nil && last != nil && first != last && first.Parent() == last.Parent() {
		first.Append(last.Children()...)
		last.Remove()
	}
}

// shell copies an element without its content.
func shell(node *xmltree.Node) *xmltree.Node {
	copied := node.Clone()
	for _, child := range copied.Children() {
		child.Remove()
	}
	return copied
}

// readsBefore reports whether the paragraph shows something ahead of the point.
func readsBefore(paragraph, point *xmltree.Node) bool {
	found, reached := false, false
	paragraph.Walk(func(node *xmltree.Node) bool {
		reached = reached || node == point
		if reached {
			return false
		}
		switch textName(node) {
		case "s", "tab", "line-break":
			found = true
		}
		found = found || (node.Kind() == xmltree.TextKind && node.Text() != "")
		return true
	})
	return found
}

// reinsert puts deleted paragraphs back where the mark is. The first one
// continues the text before the mark and the last one starts the text after it.
func (d *Document) reinsert(point *xmltree.Node, contents []*xmltree.Node) {
	if len(contents) == 0 {
		return
	}
	clones := func(node *xmltree.Node) []*xmltree.Node {
		var copied []*xmltree.Node
		for _, child := range node.Children() {
			copied = append(copied, child.Clone())
		}
		return copied
	}
	host := d.paragraphOf(point)
	if host == nil { // between blocks
		for _, content := range contents {
			point.InsertBefore(content.Clone())
		}
		return
	}
	insert := func(nodes []*xmltree.Node) {
		for _, node := range nodes {
			point.InsertBefore(node)
		}
	}
	if len(contents) == 1 {
		insert(clones(contents[0]))
		return
	}

	// With text ahead of the mark the paragraph is still itself, a heading
	// included. Otherwise it takes the form of the first deleted one.
	keep := readsBefore(host, point)

	// Split the paragraph at the mark, repeating the spans around it.
	var tail []*xmltree.Node
	node := point
	for node != host {
		_, after := siblings(node)
		parent := node.Parent()
		copied := shell(parent)
		if parent == host {
			copied = shell(contents[len(contents)-1])
		}
		copied.Append(tail...)
		copied.Append(after...)
		tail, node = []*xmltree.Node{copied}, parent
	}
	end := tail[0]
	insert(clones(contents[0]))
	for _, child := range slices.Backward(clones(contents[len(contents)-1])) {
		end.Prepend(child)
	}
	head := shell(contents[0])
	if keep {
		head = shell(host)
	}
	head.Append(host.Children()...)
	host.ReplaceWith(head)
	previous := head
	for _, middle := range contents[1 : len(contents)-1] {
		copied := middle.Clone()
		previous.InsertAfter(copied)
		previous = copied
	}
	previous.InsertAfter(end)
}
