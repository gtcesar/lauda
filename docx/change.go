package docx

// Tracked changes. Word keeps both versions side by side: inserted content is
// wrapped in w:ins, deleted content in w:del, and changed formatting stores the
// previous properties in a ...Change element.

import (
	"fmt"
	"slices"
	"strings"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/document"
	"github.com/gtcesar/lauda/internal/xmltree"
)

type revision struct {
	part string
	node *xmltree.Node
	lauda.Change
	duplicate bool // the copy of a change kept for older programs
}

// The names of the elements that record a change, and what each one means.
var changeKinds = map[string]lauda.ChangeKind{
	"ins": lauda.Insertion, "moveTo": lauda.Insertion, "cellIns": lauda.Insertion,
	"del": lauda.Deletion, "moveFrom": lauda.Deletion, "cellDel": lauda.Deletion,
	"cellMerge": lauda.Formatting, "rPrChange": lauda.Formatting, "pPrChange": lauda.Formatting,
	"sectPrChange": lauda.Formatting, "tblPrChange": lauda.Formatting, "tblPrExChange": lauda.Formatting,
	"trPrChange": lauda.Formatting, "tcPrChange": lauda.Formatting, "tblGridChange": lauda.Formatting,
	"numberingChange": lauda.Formatting,
}

// Marks that only delimit a change; they go away either way.
var changeMarks = []string{
	"moveFromRangeStart", "moveFromRangeEnd", "moveToRangeStart", "moveToRangeEnd",
	"customXmlInsRangeStart", "customXmlInsRangeEnd", "customXmlDelRangeStart", "customXmlDelRangeEnd",
	"customXmlMoveFromRangeStart", "customXmlMoveFromRangeEnd", "customXmlMoveToRangeStart", "customXmlMoveToRangeEnd",
}

// revisionParts are the stories plus the parts that only hold formatting.
func (d *Document) revisionParts() ([]string, error) {
	parts, err := dialect{d}.Stories()
	if err != nil {
		return nil, err
	}
	for _, name := range []string{"styles", "numbering"} {
		part, err := d.linkedPart(name, "", false)
		if err != nil {
			return nil, err
		}
		if part != "" && d.core.Package.Has(part) {
			parts = append(parts, part)
		}
	}
	return parts, nil
}

// revisions finds the changes and the delimiting marks, in reading order.
func (d *Document) revisions() (found []revision, marks []revision, err error) {
	parts, err := d.revisionParts()
	if err != nil {
		return nil, nil, err
	}
	for _, part := range parts {
		tree, err := d.core.Tree(part)
		if err != nil {
			return nil, nil, err
		}
		tree.Root().Walk(func(node *xmltree.Node) bool {
			name := word(node)
			if slices.Contains(changeMarks, name) {
				marks = append(marks, revision{part: part, node: node})
				return true
			}
			kind, ok := changeKinds[name]
			if !ok {
				return true
			}
			var text strings.Builder
			node.Walk(func(child *xmltree.Node) bool {
				if n := word(child); n == "t" || n == "delText" {
					text.WriteString(child.Text())
				}
				return true
			})
			r := revision{part: part, node: node, duplicate: repeated(node), Change: lauda.Change{
				Kind:   kind,
				Author: attribute(node, "author"),
				Date:   document.Date(attribute(node, "date")),
			}}
			if kind == lauda.Formatting {
				found = append(found, r)
				return false // inside are the old properties, not new changes
			}
			r.Text = text.String()
			found = append(found, r)
			return true
		})
	}
	return found, marks, nil
}

// repeated reports whether a node is in content repeated for older programs.
func repeated(node *xmltree.Node) bool {
	for ; node != nil; node = node.Parent() {
		if node.Kind() == xmltree.ElementKind && (dialect{}).Duplicate(node) {
			return true
		}
	}
	return false
}

// Changes lists the tracked changes still pending.
func (d *Document) Changes() ([]lauda.Change, error) {
	found, _, err := d.revisions()
	if err != nil {
		return nil, err
	}
	var changes []lauda.Change
	for _, r := range found {
		if r.duplicate {
			continue
		}
		changes = append(changes, r.Change)
	}
	return changes, nil
}

// AcceptChanges makes every pending change final.
func (d *Document) AcceptChanges() (int, error) { return d.resolveChanges(true) }

// RejectChanges undoes every pending change.
func (d *Document) RejectChanges() (int, error) { return d.resolveChanges(false) }

// cleanup collects what has to be tidied after the changes are applied.
type cleanup struct {
	paragraphs []revision        // paragraphs whose end mark goes away
	containers []revision        // places that may have lost their last paragraph
	references map[string]string // ids of removed notes and comments, by element
}

func (d *Document) resolveChanges(accept bool) (int, error) {
	found, marks, err := d.revisions()
	if err != nil {
		return 0, err
	}
	if !accept {
		for _, r := range found {
			// What these were before is not recorded in a form that can be put back.
			switch word(r.node) {
			case "cellMerge":
				return 0, fmt.Errorf("%w: rejecting a cell merge", lauda.ErrUnsupported)
			case "numberingChange":
				return 0, fmt.Errorf("%w: rejecting a change of numbering", lauda.ErrUnsupported)
			}
		}
	}
	count := 0
	for _, r := range found {
		if !r.duplicate {
			count++
		}
	}
	todo := &cleanup{references: map[string]string{}}
	// From the last to the first, so what is inside goes before what is around.
	for _, r := range slices.Backward(found) {
		d.core.Changed(r.part)
		if r.Kind == lauda.Formatting {
			if accept || word(r.node) == "cellMerge" {
				r.node.Remove()
			} else {
				restore(r.node)
			}
			continue
		}
		d.apply(r, (r.Kind == lauda.Insertion) == accept, todo)
	}
	for _, mark := range marks {
		mark.node.Remove()
		d.core.Changed(mark.part)
	}
	for _, p := range todo.paragraphs {
		d.join(p, todo)
	}
	for _, c := range todo.containers {
		if err := d.mend(c); err != nil {
			return 0, err
		}
	}
	if err := d.dropReferences(todo.references); err != nil {
		return 0, err
	}
	return count, nil
}

// apply keeps or removes the content of one insertion or deletion.
func (d *Document) apply(r revision, keep bool, todo *cleanup) {
	node := r.node
	parent := node.Parent()
	if parent == nil {
		return
	}
	name := word(node)
	// ancestor returns the nearest element with this name.
	ancestor := func(local string) *xmltree.Node {
		for n := node.Parent(); n != nil; n = n.Parent() {
			if word(n) == local {
				return n
			}
		}
		return nil
	}
	// drop removes an element and remembers where it was.
	drop := func(target *xmltree.Node) {
		if target == nil || target.Parent() == nil {
			return
		}
		remember(target, todo.references)
		todo.containers = append(todo.containers, revision{part: r.part, node: target.Parent()})
		target.Remove()
	}

	switch {
	case name == "cellIns" || name == "cellDel":
		cell := ancestor("tc")
		node.Remove()
		if !keep {
			drop(cell)
		}
	case word(parent) == "rPr" && parent.Parent() != nil && word(parent.Parent()) == "pPr":
		// The change is on the mark that ends the paragraph.
		p := ancestor("p")
		node.Remove()
		if !keep && p != nil {
			todo.paragraphs = append(todo.paragraphs, revision{part: r.part, node: p})
		}
	case word(parent) == "trPr":
		row := ancestor("tr")
		node.Remove()
		if !keep {
			drop(row)
		}
	case word(parent) == "numPr":
		node.Remove()
		if !keep {
			parent.Remove()
		}
	case strings.HasSuffix(parent.Name().Local, "Pr"):
		node.Remove()
	case keep:
		// Deleted text that stays becomes ordinary text again.
		revive(node)
		node.ReplaceWith(node.Children()...)
	default:
		drop(node)
	}
}

// revive renames the elements Word uses for deleted text.
func revive(node *xmltree.Node) {
	renames := map[string]string{"delText": "t", "delInstrText": "instrText"}
	var found []*xmltree.Node
	node.Walk(func(child *xmltree.Node) bool {
		if renames[word(child)] != "" {
			found = append(found, child)
		}
		return true
	})
	for _, old := range found {
		name := xmltree.Name{Prefix: old.Name().Prefix, Local: renames[old.Name().Local]}
		renamed := xmltree.NewElement(name.String())
		for _, a := range old.Attrs() {
			renamed.SetAttr(a.Name.String(), a.Value)
		}
		renamed.Append(old.Children()...)
		old.ReplaceWith(renamed)
	}
}

// restore puts back the properties recorded before a change of formatting.
func restore(change *xmltree.Node) {
	owner := change.Parent()
	if owner == nil {
		return
	}
	change.Remove()
	var old *xmltree.Node
	for _, child := range change.Children() {
		if child.Kind() == xmltree.ElementKind {
			old = child
			break
		}
	}
	if old == nil {
		return
	}
	// What the old properties do not record stays: the schema places some of
	// it before them and the rest after.
	var before, after []string
	switch word(owner) {
	case "rPr":
		before = []string{"ins", "del", "moveFrom", "moveTo"}
	case "sectPr":
		before = []string{"headerReference", "footerReference"}
	case "pPr":
		after = []string{"rPr", "sectPr"}
	case "trPr":
		after = []string{"ins", "del"}
	case "tcPr":
		after = []string{"cellIns", "cellDel", "cellMerge"}
	}
	var next *xmltree.Node
	for _, child := range owner.Children() {
		switch {
		case slices.Contains(before, word(child)):
		case slices.Contains(after, word(child)):
			if next == nil {
				next = child
			}
		default:
			child.Remove()
		}
	}
	for _, child := range old.Children() {
		if next != nil {
			next.InsertBefore(child)
		} else {
			owner.Append(child)
		}
	}
}

// join takes away the end mark of a paragraph: what is left of it moves to the
// start of the next one.
func (d *Document) join(r revision, todo *cleanup) {
	p := r.node
	parent := p.Parent()
	if parent == nil {
		return
	}
	props := childNamed(p, "pPr")
	if props != nil && childNamed(props, "sectPr") != nil {
		return // the mark also ends a section
	}
	var content []*xmltree.Node
	for _, child := range p.Children() {
		if child != props {
			content = append(content, child)
		}
	}
	var next *xmltree.Node
	siblings := parent.Children()
	for _, sibling := range siblings[slices.Index(siblings, p)+1:] {
		if name := word(sibling); name == "p" || name == "tbl" || name == "sdt" {
			if name == "p" {
				next = sibling
			}
			break
		}
	}
	switch {
	case next != nil:
		if nextProps := childNamed(next, "pPr"); nextProps != nil {
			last := nextProps
			for _, child := range content {
				last.InsertAfter(child)
				last = child
			}
		} else {
			for _, child := range slices.Backward(content) {
				next.Prepend(child)
			}
		}
	case len(content) > 0:
		return // nowhere to move it to: the paragraph stays
	}
	p.Remove()
	todo.containers = append(todo.containers, revision{part: r.part, node: parent})
}

// mend repairs a place that lost content: a table without rows or cells goes
// away, and cells and the like must end with a paragraph.
func (d *Document) mend(r revision) error {
	node := r.node
	for node != nil && (word(node) == "tr" && childNamed(node, "tc") == nil ||
		word(node) == "tbl" && childNamed(node, "tr") == nil) {
		parent := node.Parent()
		node.Remove()
		node = parent
	}
	if node == nil || !slices.Contains([]string{"body", "tc", "hdr", "ftr", "txbxContent", "footnote", "endnote", "comment"}, word(node)) {
		return nil
	}
	var last *xmltree.Node
	for _, child := range node.Children() {
		if child.Kind() == xmltree.ElementKind && word(child) != "sectPr" && word(child) != "tcPr" {
			last = child
		}
	}
	if word(node) != "body" && (last == nil || word(last) != "p") {
		b, _, err := d.builder(r.part)
		if err != nil {
			return err
		}
		node.Append(b.el("p"))
	}
	return nil
}

// remember records the notes and comments referred to by removed content.
func remember(node *xmltree.Node, references map[string]string) {
	node.Walk(func(child *xmltree.Node) bool {
		if name, ok := strings.CutSuffix(word(child), "Reference"); ok &&
			(name == "footnote" || name == "endnote" || name == "comment") {
			references[name+" "+attribute(child, "id")] = name
		}
		return true
	})
}

// dropReferences removes notes and comments whose number is gone from the text.
func (d *Document) dropReferences(references map[string]string) error {
	if len(references) == 0 {
		return nil
	}
	stories, err := dialect{d}.Stories()
	if err != nil {
		return err
	}
	for _, part := range stories {
		tree, err := d.core.Tree(part)
		if err != nil {
			return err
		}
		var gone []*xmltree.Node
		tree.Root().Walk(func(node *xmltree.Node) bool {
			name := word(node)
			switch name {
			case "commentRangeStart", "commentRangeEnd":
				name = "comment"
			}
			if _, ok := references[name+" "+attribute(node, "id")]; ok && attribute(node, "id") != "" {
				gone = append(gone, node)
				return false
			}
			return true
		})
		for _, node := range gone {
			node.Remove()
			d.core.Changed(part)
		}
	}
	return nil
}
