package docx

// Content in the middle of a line. The run that holds the mark is split in two,
// the new runs go between the halves, and each one takes the formatting of the
// mark under its own.

import (
	"fmt"
	"slices"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/document"
	"github.com/gtcesar/lauda/internal/xmltree"
)

// SetInline replaces every mark ${name} with what build adds. See lauda.Editor.
func (d *Document) SetInline(name string, build func(lauda.Paragraph)) (int, error) {
	// Fail before touching anything if content cannot be created here.
	if _, _, err := d.builder(d.mainPart); err != nil {
		return 0, err
	}
	return d.core.SetInline(inliner{d}, nil, name, build)
}

type inliner struct{ doc *Document }

// runOf is the run that holds a text node, or nil.
func runOf(node *xmltree.Node) *xmltree.Node {
	if t := node.Parent(); t != nil && t.Parent() != nil && word(t.Parent()) == "r" {
		return t.Parent()
	}
	return nil
}

func (in inliner) Draft(part string, node *xmltree.Node) (document.Draft, error) {
	b, _, err := in.doc.builder(part)
	if err != nil {
		return document.Draft{}, err
	}
	run := runOf(node)
	if run == nil || run.Parent() == nil {
		return document.Draft{}, fmt.Errorf("%w: mark outside a run of text", lauda.ErrUnsupported)
	}
	b.draft = true
	// Beside the run, so that the builder sees where it is. It never stays.
	draft := b.el("smartTag")
	run.InsertAfter(draft)
	return document.Draft{
		Node:      draft,
		Paragraph: &paragraph{builder: b, node: draft},
		Refused:   func() string { return b.refused },
	}, nil
}

// takesLinks is false inside a link or a control of plain text.
func (p *paragraph) takesLinks() bool {
	for node := p.node; node != nil; node = node.Parent() {
		switch word(node) {
		case "hyperlink":
			return false
		case "sdt":
			if childNamed(childNamed(node, "sdtPr"), "text") != nil {
				return false
			}
		}
	}
	return true
}

func (in inliner) Place(part string, node *xmltree.Node, before, after string, write document.Writer, content []*xmltree.Node) error {
	b, _, err := in.doc.builder(part)
	if err != nil {
		return err
	}
	run, t := runOf(node), node.Parent()
	properties := childNamed(run, "rPr")
	// What follows the mark goes to a second run with the same formatting.
	tail := b.el("r")
	if properties != nil {
		tail.Append(properties.Clone())
	}
	if after != "" {
		next, text := b.el("t"), xmltree.NewText("")
		next.Append(text)
		tail.Append(next)
		dialect{in.doc}.Write(text, after)
	}
	children := run.Children()
	for _, child := range slices.Clone(children[slices.Index(children, t)+1:]) {
		child.Remove()
		tail.Append(child)
	}
	if before != "" {
		write(node, before)
	} else {
		t.Remove()
	}

	previous := run
	for _, next := range append(content, tail) {
		previous.InsertAfter(next)
		previous = next
	}
	// Only now: a node outside the tree has no namespace to be known by.
	if err := in.inherit(properties, content); err != nil {
		return err
	}
	for _, half := range []*xmltree.Node{run, tail} {
		if !slices.ContainsFunc(half.Children(), func(child *xmltree.Node) bool {
			return child.Kind() == xmltree.ElementKind && word(child) != "rPr"
		}) {
			half.Remove()
		}
	}
	return nil
}

// The order the schema asks for inside w:rPr.
var runProperties = []string{
	"rStyle", "rFonts", "b", "bCs", "i", "iCs", "caps", "smallCaps", "strike", "dstrike", "outline",
	"shadow", "emboss", "imprint", "noProof", "snapToGrid", "vanish", "webHidden", "color", "spacing",
	"w", "kern", "position", "sz", "szCs", "highlight", "u", "effect", "bdr", "shd", "fitText",
	"vertAlign", "rtl", "cs", "em", "lang", "eastAsianLayout", "specVanish", "oMath",
}

// inherit puts the formatting of the mark under that of every new run,
// including the runs of a link.
func (in inliner) inherit(base *xmltree.Node, content []*xmltree.Node) error {
	if base == nil {
		return nil
	}
	for _, node := range content {
		switch word(node) {
		case "r":
			if err := in.merge(base, node); err != nil {
				return err
			}
		case "hyperlink":
			if err := in.inherit(base, node.Children()); err != nil {
				return err
			}
		}
	}
	return nil
}

// Properties that would hide, or contradict, the one set.
var rivals = map[string][]string{
	"caps": {"smallCaps"}, "smallCaps": {"caps"},
	"strike": {"dstrike"}, "dstrike": {"strike"},
	"shd": {"highlight"}, // the highlighter covers the shading
}

// merge gives a run the properties of base that it does not set itself.
func (in inliner) merge(base, run *xmltree.Node) error {
	own := childNamed(run, "rPr")
	set := map[string]*xmltree.Node{}
	var others []*xmltree.Node // extensions of newer versions, kept at the end
	add := func(props *xmltree.Node, skip map[string]bool) {
		if props == nil {
			return
		}
		for _, child := range props.Children() {
			switch name := word(child); {
			case child.Kind() != xmltree.ElementKind || name == "rPrChange" || skip[name]:
			case name != "":
				set[name] = child.Clone()
			default:
				others = append(others, child.Clone())
			}
		}
	}
	// A character style must show, so what it sets is not taken from the mark:
	// direct formatting would hide it.
	styled := map[string]bool{}
	if style := childNamed(own, "rStyle"); style != nil {
		var err error
		if styled, err = in.doc.styleSets(attribute(style, "val")); err != nil {
			return err
		}
		styled["rStyle"] = true
	}
	add(base, styled)
	if own != nil {
		for _, child := range own.Children() {
			for _, rival := range rivals[word(child)] {
				delete(set, rival)
			}
		}
	}
	around := set["lang"]
	add(own, nil)
	// A language says nothing about the other scripts: theirs stays.
	if lang := set["lang"]; around != nil && lang != around {
		for _, a := range around.Attrs() {
			if _, said := lang.Attr(a.Name.String()); !said {
				lang.SetAttr(a.Name.String(), a.Value)
			}
		}
	}

	merged := xmltree.NewElement(base.Name().String())
	for _, name := range runProperties {
		if node := set[name]; node != nil {
			merged.Append(node)
		}
	}
	merged.Append(others...)
	if own != nil {
		own.Remove()
	}
	if len(merged.Children()) > 0 {
		run.Prepend(merged)
	}
	return nil
}

// styleSets names the run properties a style and those it is based on set.
func (d *Document) styleSets(id string) (map[string]bool, error) {
	names := map[string]bool{}
	part, err := d.stylesPart(false)
	if err != nil || part == "" {
		return names, err
	}
	tree, err := d.core.Tree(part)
	if err != nil {
		return nil, err
	}
	styles := map[string]*xmltree.Node{}
	for _, style := range tree.Root().Children() {
		if word(style) == "style" {
			styles[attribute(style, "styleId")] = style
		}
	}
	for seen := map[string]bool{}; styles[id] != nil && !seen[id]; {
		seen[id] = true
		style := styles[id]
		if props := childNamed(style, "rPr"); props != nil {
			for _, child := range props.Children() {
				names[word(child)] = true
			}
		}
		parent := childNamed(style, "basedOn")
		if parent == nil {
			break
		}
		id = attribute(parent, "val")
	}
	return names, nil
}

// Copy removes the references to notes and comments, which exist once, and the
// bookmarks, and gives the drawings numbers of their own.
func (in inliner) Copy(part string, nodes []*xmltree.Node) error {
	var references []*xmltree.Node
	for _, root := range nodes {
		root.Walk(func(node *xmltree.Node) bool {
			switch word(node) {
			case "commentRangeStart", "commentRangeEnd", "commentReference", "footnoteReference", "endnoteReference":
				references = append(references, node)
			}
			return true
		})
	}
	for _, node := range references {
		removeReference(node)
	}
	return repeater{in.doc}.Renew(part, nodes)
}

// Discard removes the notes and comments written for content that is not used.
func (in inliner) Discard(_ string, draft *xmltree.Node) error {
	in.doc.bookmarks = nil // read again, without the ones just dropped
	unused := map[string]map[string]bool{}
	draft.Walk(func(node *xmltree.Node) bool {
		for _, kind := range []string{"footnote", "endnote", "comment"} {
			if word(node) == kind+"Reference" {
				if unused[kind] == nil {
					unused[kind] = map[string]bool{}
				}
				unused[kind][attribute(node, "id")] = true
			}
		}
		return true
	})
	types := map[string]string{"footnote": footnotesType, "endnote": endnotesType, "comment": commentsType}
	for kind, ids := range unused {
		part, err := in.doc.linkedPart(kind+"s", types[kind], false)
		if err != nil || part == "" {
			return err
		}
		tree, err := in.doc.core.Tree(part)
		if err != nil {
			return err
		}
		for _, node := range slices.Clone(tree.Root().Children()) {
			if word(node) == kind && ids[attribute(node, "id")] {
				node.Remove()
				in.doc.core.Changed(part)
			}
		}
	}
	return nil
}
