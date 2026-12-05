package docx

// Where new content goes: the end of the body, or the place of a mark.

import (
	"fmt"

	"github.com/gtcesar/lauda"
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
	return &container{builder: b, parent: body, before: childNamed(body, "sectPr")}, nil
}

// SetBlock replaces each paragraph whose whole text is ${name} with whatever
// build adds, for example a table. It returns how many places were replaced.
func (d *Document) SetBlock(name string, build func(lauda.Container)) (int, error) {
	marks, err := d.Alone(name)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, mark := range marks {
		b, _, err := d.builder(mark.Part)
		if err != nil {
			return count, err
		}
		parent := mark.Node.Parent()
		build(&container{builder: b, parent: parent, before: mark.Node})
		removeMark(b, parent, mark.Node)
		d.Changed(mark.Part)
		if !mark.Duplicate {
			count++
		}
	}
	return count, nil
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

// childNamed finds a direct child element by its local name.
func childNamed(node *xmltree.Node, name string) *xmltree.Node {
	for _, child := range node.Children() {
		if child.Kind() == xmltree.ElementKind && child.Name().Local == name {
			return child
		}
	}
	return nil
}
