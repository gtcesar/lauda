package odt

// Where new content goes: the end of the body, or the place of a mark.

import (
	"fmt"
	"slices"
	"strings"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/document"
	"github.com/gtcesar/lauda/internal/xmltree"
)

// officeText returns the builder of content.xml and the element of the body.
func (d *Document) officeText() (*builder, *xmltree.Node, error) {
	b, err := d.builder(contentName)
	if err != nil {
		return nil, nil, err
	}
	text := childElement(childElement(b.root, "office:body"), "office:text")
	if text == nil {
		return nil, nil, fmt.Errorf("%w: document has no body", lauda.ErrWrongFormat)
	}
	return b, text, nil
}

// Body is the main content of the document. New blocks go at its end.
func (d *Document) Body() (lauda.Container, error) {
	b, text, err := d.officeText()
	if err != nil {
		return nil, err
	}
	return &container{builder: b, parent: text, body: true}, nil
}

// SetBlock replaces each paragraph whose whole text is ${name} with whatever
// build adds. It returns how many places were replaced. If one of those
// paragraphs also holds something that would be lost, such as a picture, a note
// or a comment, or is inside a list item, it returns ErrUnsupported and changes
// nothing.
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
		parent := mark.Node.Parent()
		if parent == nil {
			return 0, fmt.Errorf("%w: paragraph outside a document", lauda.ErrWrongFormat)
		}
		// A list item only holds paragraphs and lists.
		if parent.Is("text:list-item") {
			return 0, fmt.Errorf("%w: block inside a list item", lauda.ErrUnsupported)
		}
		what := holds(mark.Node)
		if what == "" && bookmarked(mark.Node) {
			what = "a bookmark"
		}
		if what != "" {
			return 0, fmt.Errorf("%w: a paragraph to be replaced also holds %s", lauda.ErrUnsupported, what)
		}
	}
	// Everything is built first, beside the marks, so that it is all or nothing.
	var built []*xmltree.Node
	follows := make([]bool, len(marks)) // the content goes after the paragraph
	done := false
	// A defer also runs if build panics.
	defer func() {
		if done {
			return
		}
		d.bookmarks = nil // read again, without the ones just dropped
		for _, node := range built {
			node.Remove()
			d.core.Removed(node)
		}
	}()
	for i, mark := range marks {
		b, err := d.builder(mark.Part)
		if err != nil {
			return 0, err
		}
		parent := mark.Node.Parent()
		// A paragraph that starts a page or a section stays, empty, and the
		// content follows it.
		next := mark.Node
		if follows[i] = b.breakOf(mark.Node) != "" || b.breaksBefore(mark.Node); follows[i] {
			next = nextSibling(mark.Node)
		}
		before := parent.Children()
		refused := d.core.Trial(func() {
			build(&container{builder: b, parent: parent, before: next, place: true})
		})
		for _, node := range parent.Children() {
			if !slices.Contains(before, node) {
				built = append(built, node)
			}
		}
		if refused != nil {
			return 0, refused
		}
	}
	done = true

	for i, mark := range marks {
		if follows[i] {
			for _, child := range mark.Node.Children() {
				child.Remove()
			}
		} else {
			mark.Node.Remove()
		}
		d.core.Changed(mark.Part)
	}
	return len(marks), nil
}

// holds names what the paragraph has that text extraction does not show, or "".
func holds(paragraph *xmltree.Node) string {
	found := ""
	paragraph.Walk(func(node *xmltree.Node) bool {
		name := textName(node)
		switch office := officeElement(node); {
		case found != "":
			return false
		case node.Kind() != xmltree.ElementKind:
		case strings.HasSuffix(node.Namespace(), ":drawing:1.0") || strings.HasSuffix(node.Namespace(), ":dr3d:1.0"):
			found = "a picture or shape"
		case name == "note":
			found = "a note"
		case office == "annotation" || office == "annotation-end":
			found = "a comment"
		case name == "change" || name == "change-start" || name == "change-end":
			found = "a tracked change"
		}
		return found == ""
	})
	return found
}

func nextSibling(node *xmltree.Node) *xmltree.Node {
	siblings := node.Parent().Children()
	for i, sibling := range siblings {
		if sibling == node && i+1 < len(siblings) {
			return siblings[i+1]
		}
	}
	return nil
}
