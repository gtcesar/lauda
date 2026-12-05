package odt

// Content in the middle of a line. In OpenDocument a span inside another keeps
// the formatting of the outer one, so what is added only has to go where the
// mark was.

import (
	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/document"
	"github.com/gtcesar/lauda/internal/xmltree"
)

// SetInline replaces every mark ${name} with what build adds. See lauda.Editor.
func (d *Document) SetInline(name string, build func(lauda.Paragraph)) (int, error) {
	// Fail before touching anything if content cannot be created here.
	if _, err := d.builder(contentName); err != nil {
		return 0, err
	}
	return d.core.SetInline(inliner{d}, nil, name, build)
}

type inliner struct{ doc *Document }

func (in inliner) Draft(part string, node *xmltree.Node) (document.Draft, error) {
	b, err := in.doc.builder(part)
	if err != nil {
		return document.Draft{}, err
	}
	// Beside the mark, so that the builder sees where it is. It never stays.
	draft := b.el("text:span")
	node.InsertAfter(draft)
	return document.Draft{
		Node:      draft,
		Paragraph: &paragraph{builder: b, node: draft},
		Refused:   func() string { return b.refused },
	}, nil
}

func (in inliner) Place(_ string, node *xmltree.Node, before, after string, content []*xmltree.Node) error {
	head, tail := xmltree.NewText(""), xmltree.NewText("")
	for _, next := range append(append([]*xmltree.Node{head}, content...), tail) {
		node.InsertBefore(next)
	}
	node.Remove()
	dialect{in.doc}.Write(head, before)
	dialect{in.doc}.Write(tail, after)
	return nil
}

// Copy has nothing to do: no content of a .odt is written twice.
func (inliner) Copy(string, []*xmltree.Node) error { return nil }

// Discard has little to do: notes and comments are written in the text itself.
func (in inliner) Discard(string, *xmltree.Node) error {
	in.doc.bookmarks = nil // read again, without the ones just dropped
	return nil
}
