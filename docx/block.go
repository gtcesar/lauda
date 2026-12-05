package docx

// Where new content goes: the end of the body, or the place of a mark.

import (
	"fmt"
	"slices"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/document"
	"github.com/gtcesar/lauda/internal/xmltree"
)

// Body is the main content of the document. New blocks go at its end.
func (d *Document) Body() (lauda.Container, error) {
	b, root, err := d.builder(d.mainPart)
	if err != nil {
		return nil, err
	}
	body := childNamed(root, "body")
	if body == nil {
		return nil, fmt.Errorf("%w: document has no body", lauda.ErrWrongFormat)
	}
	// The last w:sectPr sets up the page and must remain the last element.
	return &container{builder: b, parent: body, body: true}, nil
}

// SetBlock replaces each paragraph whose whole text is ${name} with whatever
// build adds, for example a table. It returns how many places were replaced.
// If one of those paragraphs also holds something that would be lost, such as a
// picture, a note or a comment, it returns ErrUnsupported and changes nothing.
func (d *Document) SetBlock(name string, build func(lauda.Container)) (int, error) {
	return d.setBlock(nil, name, build)
}

// setBlock is SetBlock in the whole document or in a scope.
func (d *Document) setBlock(scope *document.Scope, name string, build func(lauda.Container)) (int, error) {
	marks, err := d.core.Alone(scope, name)
	if err != nil {
		return 0, err
	}
	// Check every place before touching any of them.
	for _, mark := range marks {
		if mark.Node.Parent() == nil {
			return 0, fmt.Errorf("%w: paragraph outside a document", lauda.ErrWrongFormat)
		}
		what := holds(mark.Node)
		if what == "" && bookmarked(mark.Node) {
			what = "a bookmark"
		}
		if what != "" {
			return 0, fmt.Errorf("%w: a paragraph to be replaced also holds %s", lauda.ErrUnsupported, what)
		}
	}
	paragraphs := make([]*xmltree.Node, len(marks))
	for i, mark := range marks {
		paragraphs[i] = mark.Node
	}
	twins := d.core.Twins(paragraphs)
	built := make([][]*xmltree.Node, len(marks))
	count := 0
	for i, mark := range marks {
		b, _, err := d.builder(mark.Part)
		if err != nil {
			return count, err
		}
		parent := mark.Node.Parent()
		keepPageBreak(b, mark.Node)
		if j := twins[i]; j >= 0 {
			var copies []*xmltree.Node
			for _, node := range built[j] {
				copied := node.Clone()
				mark.Node.InsertBefore(copied)
				copies = append(copies, copied)
			}
			if err := (inliner{d}).Copy(mark.Part, copies); err != nil {
				return count, err
			}
		} else {
			before := parent.Children()
			build(&container{builder: b, parent: parent, before: mark.Node, place: true})
			for _, node := range parent.Children() {
				if !slices.Contains(before, node) {
					built[i] = append(built[i], node)
				}
			}
		}
		removeMark(b, parent, mark.Node)
		d.core.Changed(mark.Part)
		if !mark.Duplicate {
			count++
		}
	}
	return count, nil
}

const mathNamespace = "http://schemas.openxmlformats.org/officeDocument/2006/math"

// What a paragraph may hold besides text, and would go away with it.
var heldContent = map[string]string{
	"drawing": "a picture or shape", "pict": "a picture or shape", "object": "an object",
	"footnoteReference": "a note", "endnoteReference": "a note",
	"footnoteRef": "the number of a note", "endnoteRef": "the number of a note",
	"commentRangeStart": "a comment", "commentRangeEnd": "a comment",
	"commentReference": "a comment", "annotationRef": "a comment",
	"sym": "a symbol", "del": "a tracked deletion", "moveFrom": "a tracked move",
}

// holds names what the paragraph has that text extraction does not show, or "".
func holds(paragraph *xmltree.Node) string {
	found := ""
	paragraph.Walk(func(node *xmltree.Node) bool {
		switch name := word(node); {
		case found != "" || name == "pPr":
			return false
		case heldContent[name] != "":
			found = heldContent[name]
		case name == "br" && (attribute(node, "type") == "page" || attribute(node, "type") == "column"):
			found = "a page or column break"
		case node.Kind() == xmltree.ElementKind && node.Namespace() == mathNamespace:
			found = "an equation"
		}
		return found == ""
	})
	return found
}

// keepPageBreak leaves a "page break before" where it was: it moves to an empty
// paragraph that stays ahead of the new content.
func keepPageBreak(b *builder, paragraph *xmltree.Node) {
	props := childNamed(paragraph, "pPr")
	if props == nil {
		return
	}
	pageBreak := childNamed(props, "pageBreakBefore")
	if pageBreak == nil {
		return
	}
	switch attribute(pageBreak, "val") {
	case "0", "false", "off":
		return
	}
	keep, keepProps := b.el("p"), b.el("pPr")
	pageBreak.Remove()
	keepProps.Append(pageBreak)
	keep.Append(keepProps)
	paragraph.InsertBefore(keep)
}

// removeMark takes the paragraph of the mark away without breaking the rules
// of the format.
func removeMark(b *builder, parent, paragraph *xmltree.Node) {
	// A paragraph that ends a section has to stay; only its text goes.
	if props := childNamed(paragraph, "pPr"); props != nil && childNamed(props, "sectPr") != nil {
		for _, child := range paragraph.Children() {
			if child != props {
				child.Remove()
			}
		}
		return
	}
	paragraph.Remove()

	// Cells, headers and text boxes must end with a paragraph.
	if parent.Name().Local == "body" {
		return
	}
	children := parent.Children()
	for i := len(children) - 1; i >= 0; i-- {
		if children[i].Kind() == xmltree.ElementKind {
			if children[i].Name().Local != "p" {
				break
			}
			return
		}
	}
	parent.Append(b.el("p"))
}

// childNamed finds a direct child element by its local name; nil has none.
func childNamed(node *xmltree.Node, name string) *xmltree.Node {
	if node == nil {
		return nil
	}
	for _, child := range node.Children() {
		if child.Kind() == xmltree.ElementKind && child.Name().Local == name {
			return child
		}
	}
	return nil
}
