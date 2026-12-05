package odt

// Comments are annotations written in the text itself. A second element marks
// where the commented stretch ends.

import (
	"fmt"
	"strings"
	"time"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/document"
	"github.com/gtcesar/lauda/internal/xmltree"
)

// AddComment comments on what the paragraph holds so far.
func (p *paragraph) AddComment(author string) lauda.Paragraph {
	p.doc.core.Writing(p.node)
	// Returned on failure, so that chained calls still work.
	detached := &paragraph{builder: p.builder, node: p.el("text:p")}
	inside := false
	for node := p.node; node != nil; node = node.Parent() {
		inside = inside || textName(node) == "note" || node.Is("office:annotation")
	}
	if p.part != contentName || inside {
		p.doc.core.Fail(fmt.Errorf("%w: comment outside the body", lauda.ErrUnsupported))
		return detached
	}
	name := p.doc.newName("LComment")
	annotation := p.el("office:annotation", "office:name", name)
	creator, date, content := p.el("dc:creator"), p.el("dc:date"), p.el("text:p")
	creator.Append(xmltree.NewText(author))
	date.Append(xmltree.NewText(time.Now().Format(document.DateLayout)))
	annotation.Append(creator, date, content)
	p.node.Prepend(annotation)
	p.node.Append(p.el("office:annotation-end", "office:name", name))
	p.doc.core.Changed(p.part)
	return &paragraph{builder: p.builder, node: content}
}

// officeElement returns the local name of an element of the office namespace.
func officeElement(node *xmltree.Node) string {
	if node.Kind() != xmltree.ElementKind || node.Namespace() != namespaces[0].uri {
		return ""
	}
	return node.Name().Local
}

// find collects the elements of every story that match, leaving out what was
// deleted and is only kept in the list of tracked changes.
func (d *Document) find(match func(*xmltree.Node) bool) (found []*xmltree.Node, parts []string, err error) {
	stories, err := dialect{d}.Stories()
	if err != nil {
		return nil, nil, err
	}
	for _, part := range stories {
		tree, err := d.core.Tree(part)
		if err != nil {
			return nil, nil, err
		}
		tree.Root().Walk(func(node *xmltree.Node) bool {
			if textName(node) == "tracked-changes" {
				return false
			}
			if match(node) {
				found, parts = append(found, node), append(parts, part)
			}
			return true
		})
	}
	return found, parts, nil
}

// childText returns the text of the first child with this local name.
func childText(node *xmltree.Node, local string) string {
	if node != nil {
		for _, child := range node.Children() {
			if child.Kind() == xmltree.ElementKind && child.Name().Local == local {
				return child.Text()
			}
		}
	}
	return ""
}

// paragraphsText joins the text of the paragraphs inside a node.
func (d *Document) paragraphsText(node *xmltree.Node) string {
	var lines []string
	node.Walk(func(child *xmltree.Node) bool {
		if (dialect{d}).IsParagraph(child) {
			lines = append(lines, d.core.PlainText(child))
			return false
		}
		return true
	})
	return strings.Join(lines, "\n")
}

// Comments lists the comments of the document.
func (d *Document) Comments() ([]lauda.Comment, error) {
	found, _, err := d.find(func(n *xmltree.Node) bool { return officeElement(n) == "annotation" })
	if err != nil {
		return nil, err
	}
	var comments []lauda.Comment
	for _, node := range found {
		comments = append(comments, lauda.Comment{
			Author: childText(node, "creator"),
			Date:   document.Date(childText(node, "date")),
			Text:   d.paragraphsText(node),
		})
	}
	return comments, nil
}

// RemoveComments deletes every comment.
func (d *Document) RemoveComments() (int, error) {
	found, parts, err := d.find(func(n *xmltree.Node) bool {
		name := officeElement(n)
		return name == "annotation" || name == "annotation-end"
	})
	if err != nil {
		return 0, err
	}
	count := 0
	for i, node := range found {
		if officeElement(node) == "annotation" {
			count++
		}
		node.Remove()
		d.core.Changed(parts[i])
	}
	return count, nil
}
