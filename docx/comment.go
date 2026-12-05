package docx

// Comments live in a part of their own. The text only marks where each one
// starts and ends and where its balloon is anchored.

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/document"
	"github.com/gtcesar/lauda/internal/xmltree"
)

const commentsType = "application/vnd.openxmlformats-officedocument.wordprocessingml.comments+xml"

// AddComment comments on what the paragraph holds so far.
func (p *paragraph) AddComment(author string) lauda.Paragraph {
	p.doc.core.Writing(p.node)
	// Returned on failure, so that chained calls still work.
	detached := &paragraph{builder: p.builder, node: p.el("p")}
	d := p.doc
	if p.part != d.mainPart {
		d.core.Fail(fmt.Errorf("%w: comment outside the body", lauda.ErrUnsupported))
		return detached
	}
	textStyle, err := d.ensureStyle(lauda.NamedStyle{Name: "annotation text", Text: lauda.TextStyle{Size: 10}})
	var referenceStyle, part string
	if err == nil {
		referenceStyle, err = d.ensureStyle(lauda.NamedStyle{
			Name: "annotation reference", Character: true, Text: lauda.TextStyle{Size: 8},
		})
	}
	if err == nil {
		part, err = d.linkedPart("comments", commentsType, true)
	}
	var b *builder
	var root *xmltree.Node
	if err == nil {
		b, root, err = d.builder(part)
	}
	if err != nil {
		d.core.Fail(err)
		return detached
	}

	next := 0
	for _, comment := range root.Children() {
		if word(comment) == "comment" {
			next = max(next, number(comment, "id")+1)
		}
	}
	id := strconv.Itoa(next)

	styled := func(b *builder, child *xmltree.Node) *xmltree.Node {
		run, props := b.el("r"), b.el("rPr")
		props.Append(b.el("rStyle", "val", referenceStyle))
		run.Append(props, child)
		return run
	}
	comment := b.el("comment", "id", id, "author", author, "date", time.Now().Format(document.DateLayout))
	content, props := b.el("p"), b.el("pPr")
	props.Append(b.el("pStyle", "val", textStyle))
	content.Append(props, styled(b, b.el("annotationRef")))
	comment.Append(content)
	root.Append(comment)
	d.core.Changed(part)

	start := p.el("commentRangeStart", "id", id)
	if properties := childNamed(p.node, "pPr"); properties != nil {
		properties.InsertAfter(start)
	} else {
		p.node.Prepend(start)
	}
	p.node.Append(p.el("commentRangeEnd", "id", id), styled(p.builder, p.el("commentReference", "id", id)))
	d.core.Changed(p.part)
	return &paragraph{builder: b, node: content}
}

// commentNodes returns the comments of the document and the part holding them.
func (d *Document) commentNodes() (string, []*xmltree.Node, error) {
	part, err := d.linkedPart("comments", commentsType, false)
	if err != nil || part == "" {
		return "", nil, err
	}
	tree, err := d.core.Tree(part)
	if err != nil {
		return "", nil, err
	}
	var found []*xmltree.Node
	for _, node := range tree.Root().Children() {
		if word(node) == "comment" {
			found = append(found, node)
		}
	}
	return part, found, nil
}

// Comments lists the comments of the document.
func (d *Document) Comments() ([]lauda.Comment, error) {
	_, nodes, err := d.commentNodes()
	if err != nil {
		return nil, err
	}
	var comments []lauda.Comment
	for _, node := range nodes {
		var lines []string
		node.Walk(func(child *xmltree.Node) bool {
			if word(child) == "p" {
				lines = append(lines, d.core.PlainText(child))
			}
			return true
		})
		comments = append(comments, lauda.Comment{
			Author: attribute(node, "author"),
			Date:   document.Date(attribute(node, "date")),
			Text:   strings.Join(lines, "\n"),
		})
	}
	return comments, nil
}

// RemoveComments deletes every comment and the marks they left in the text.
func (d *Document) RemoveComments() (int, error) {
	part, nodes, err := d.commentNodes()
	if err != nil {
		return 0, err
	}
	stories, err := dialect{d}.Stories()
	if err != nil {
		return 0, err
	}
	for _, name := range stories {
		if name == part {
			continue
		}
		tree, err := d.core.Tree(name)
		if err != nil {
			return 0, err
		}
		var marks []*xmltree.Node
		tree.Root().Walk(func(node *xmltree.Node) bool {
			if slices.Contains([]string{"commentRangeStart", "commentRangeEnd", "commentReference"}, word(node)) {
				marks = append(marks, node)
			}
			return true
		})
		for _, mark := range marks {
			removeReference(mark)
			d.core.Changed(name)
		}
	}
	for _, node := range nodes {
		node.Remove()
	}
	if len(nodes) > 0 {
		d.core.Changed(part)
	}
	// Newer versions of Word keep extra data about each comment in other parts.
	rels, err := d.core.Package.Relationships(d.mainPart)
	if err != nil {
		return 0, err
	}
	for _, r := range rels {
		for _, kind := range []string{"/commentsExtended", "/commentsIds", "/commentsExtensible"} {
			name := d.core.Package.Name(resolve(d.mainPart, r))
			if !strings.HasSuffix(r.Type, kind) || !d.core.Package.Has(name) {
				continue
			}
			tree, err := d.core.Tree(name)
			if err != nil {
				return 0, err
			}
			for _, child := range tree.Root().Children() {
				child.Remove()
				d.core.Changed(name)
			}
		}
	}
	return len(nodes), nil
}

// removeReference removes a mark and the run left empty around it.
func removeReference(mark *xmltree.Node) {
	run := mark.Parent()
	mark.Remove()
	if run == nil || word(run) != "r" {
		return
	}
	for _, child := range run.Children() {
		if child.Kind() == xmltree.ElementKind && word(child) != "rPr" {
			return
		}
	}
	run.Remove()
}
