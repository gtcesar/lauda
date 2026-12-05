package odt

// Where new content goes: the end of the body, or the place of a mark.

import (
	"fmt"

	"github.com/gtcesar/lauda"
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
// build adds. It returns how many places were replaced.
func (d *Document) SetBlock(name string, build func(lauda.Container)) (int, error) {
	marks, err := d.core.Alone(name)
	if err != nil {
		return 0, err
	}
	for count, mark := range marks {
		b, err := d.builder(mark.Part)
		if err != nil {
			return count, err
		}
		parent := mark.Node.Parent()
		// A list item only holds paragraphs and lists.
		if parent.Is("text:list-item") {
			return count, fmt.Errorf("%w: block inside a list item", lauda.ErrUnsupported)
		}
		// A paragraph that starts a page or a section stays, empty, and the
		// content follows it.
		if b.breakOf(mark.Node) != "" {
			after := &container{builder: b, parent: parent, before: nextSibling(mark.Node)}
			for _, child := range mark.Node.Children() {
				child.Remove()
			}
			build(after)
		} else {
			build(&container{builder: b, parent: parent, before: mark.Node})
			mark.Node.Remove()
		}
		d.core.Changed(mark.Part)
	}
	return len(marks), nil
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
