package docx

// Links, bookmarks, footnotes and endnotes.

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/document"
	"github.com/gtcesar/lauda/internal/xmltree"
)

const (
	footnotesType = "application/vnd.openxmlformats-officedocument.wordprocessingml.footnotes+xml"
	endnotesType  = "application/vnd.openxmlformats-officedocument.wordprocessingml.endnotes+xml"
)

// ensureStyle creates a style Word has built in, if the document lacks it, and
// returns its id.
func (d *Document) ensureStyle(style lauda.NamedStyle) (string, error) {
	found, err := d.findStyle(style.Name, style.Character)
	if err != nil {
		return "", err
	}
	if found == nil {
		if err := d.DefineStyle(style); err != nil {
			return "", err
		}
		if found, err = d.findStyle(style.Name, style.Character); err != nil || found == nil {
			return "", fmt.Errorf("%w: %q (%v)", lauda.ErrUnknownStyle, style.Name, err)
		}
	}
	return found.ID, nil
}

// AddLink appends a clickable run. Without a style of its own the text gets the
// "Hyperlink" style of the document.
func (p *paragraph) AddLink(target, text string, style ...lauda.TextStyle) lauda.Paragraph {
	p.doc.core.Writing(p.node)
	anchor, address, err := document.Link(target)
	if err != nil {
		p.doc.core.Fail(err)
		return p.AddText(text, style...)
	}
	if !p.takesLinks() {
		p.refused = "a link"
		if !p.draft {
			p.doc.core.Fail(fmt.Errorf("%w: a link cannot go in this paragraph", lauda.ErrUnsupported))
		}
		return p
	}
	s := first(style)
	if s.Style == "" {
		id, err := p.doc.ensureStyle(lauda.NamedStyle{
			Name: "Hyperlink", Character: true,
			Text: lauda.TextStyle{Color: "0563C1", Underline: true},
		})
		if err != nil {
			p.doc.core.Fail(err)
			return p
		}
		s.Style = id
	}
	link := p.el("hyperlink")
	if anchor != "" {
		link.SetAttr(p.prefix+"anchor", anchor)
	} else {
		// External addresses are kept in the relationships of the part.
		id, err := p.doc.core.Package.AddExternalRelationship(p.part, relationships+"/hyperlink", address)
		if err != nil {
			p.doc.core.Fail(err)
			return p
		}
		link.SetAttr("xmlns:r", relationships)
		link.SetAttr("r:id", id)
	}
	// The run is built as usual and then moved inside the link.
	inside := &paragraph{builder: p.builder, node: link}
	inside.AddText(text, s)
	p.node.Append(link)
	p.doc.core.Changed(p.part)
	return p
}

// nextBookmarkID returns a number no bookmark of the document uses.
func (d *Document) nextBookmarkID() (int, error) {
	if d.bookmarks == nil {
		if err := d.readBookmarks(); err != nil {
			return 0, err
		}
	}
	d.bookmarkID++
	return d.bookmarkID, nil
}

// readBookmarks collects the names and the highest id in use.
func (d *Document) readBookmarks() error {
	stories, err := dialect{d}.Stories()
	if err != nil {
		return err
	}
	d.bookmarks, d.tocNumber = map[string]bool{}, 0
	for _, name := range stories {
		tree, err := d.core.Tree(name)
		if err != nil {
			return err
		}
		tree.Root().Walk(func(node *xmltree.Node) bool {
			if word(node) == "bookmarkStart" {
				d.bookmarks[strings.ToLower(attribute(node, "name"))] = true
				d.bookmarkID = max(d.bookmarkID, number(node, "id"))
			}
			return true
		})
	}
	return nil
}

// bookmark creates the pair of elements that delimit a bookmark.
func (b *builder) bookmark(name string) (start, end *xmltree.Node, err error) {
	id, err := b.doc.nextBookmarkID()
	if err != nil {
		return nil, nil, err
	}
	b.doc.bookmarks[strings.ToLower(name)] = true
	number := strconv.Itoa(id)
	return b.el("bookmarkStart", "id", number, "name", name), b.el("bookmarkEnd", "id", number), nil
}

// AddBookmark marks the current end of the paragraph.
func (p *paragraph) AddBookmark(name string) lauda.Paragraph {
	p.doc.core.Writing(p.node)
	err := document.CheckBookmark(name)
	if err == nil && p.doc.bookmarks == nil {
		err = p.doc.readBookmarks()
	}
	if err == nil && p.doc.bookmarks[strings.ToLower(name)] {
		err = fmt.Errorf("%w: bookmark %q already exists", lauda.ErrInvalidReference, name)
	}
	var start, end *xmltree.Node
	if err == nil {
		start, end, err = p.bookmark(name)
	}
	if err != nil {
		p.doc.core.Fail(err)
		return p
	}
	p.node.Append(start, end)
	p.doc.core.Changed(p.part)
	return p
}

// AddFootnote adds a note at the foot of the page.
func (p *paragraph) AddFootnote() lauda.Paragraph { return p.note("footnote", footnotesType) }

// AddEndnote adds a note at the end of the document.
func (p *paragraph) AddEndnote() lauda.Paragraph { return p.note("endnote", endnotesType) }

// notes returns the part of one kind of note and its builder. A new part starts
// with the two lines Word draws above the notes, stored as special notes.
func (d *Document) notes(kind, contentType string) (*builder, *xmltree.Node, error) {
	part, err := d.linkedPart(kind+"s", contentType, true)
	if err != nil {
		return nil, nil, err
	}
	b, root, err := d.builder(part)
	if err != nil {
		return nil, nil, err
	}
	if childNamed(root, kind) == nil {
		for _, special := range []struct{ id, kind, element string }{
			{"-1", "separator", "separator"},
			{"0", "continuationSeparator", "continuationSeparator"},
		} {
			note := b.el(kind, "type", special.kind, "id", special.id)
			p, run := b.el("p"), b.el("r")
			run.Append(b.el(special.element))
			p.Append(run)
			note.Append(p)
			root.Append(note)
		}
		d.core.Changed(part)
	}
	return b, root, nil
}

// noteStyles makes sure the styles of one kind of note exist.
func (d *Document) noteStyles(kind string) (text, reference string, err error) {
	text, err = d.ensureStyle(lauda.NamedStyle{Name: kind + " text", Text: lauda.TextStyle{Size: 9}})
	if err != nil {
		return "", "", err
	}
	name := kind + " reference"
	found, err := d.findStyle(name, true)
	if err != nil {
		return "", "", err
	}
	if found != nil {
		return text, found.ID, nil
	}
	if reference, err = d.ensureStyle(lauda.NamedStyle{Name: name, Character: true}); err != nil {
		return "", "", err
	}
	// TextStyle has no superscript, so it is written straight into the style.
	part, err := d.stylesPart(true)
	if err != nil {
		return "", "", err
	}
	b, _, err := d.builder(part)
	if err != nil {
		return "", "", err
	}
	if found, err = d.findStyle(name, true); err != nil {
		return "", "", err
	}
	props := b.el("rPr")
	props.Append(b.el("vertAlign", "val", "superscript"))
	found.node.Append(props)
	d.core.Changed(part)
	return text, reference, nil
}

// note writes the number in the paragraph and the note in its own part.
func (p *paragraph) note(kind, contentType string) lauda.Paragraph {
	p.doc.core.Writing(p.node)
	// Returned on failure, so that chained calls still work.
	detached := &paragraph{builder: p.builder, node: p.el("p")}
	d := p.doc
	if p.part != d.mainPart {
		d.core.Fail(fmt.Errorf("%w: note outside the body", lauda.ErrUnsupported))
		return detached
	}
	textStyle, referenceStyle, err := d.noteStyles(kind)
	if err != nil {
		d.core.Fail(err)
		return detached
	}
	b, root, err := d.notes(kind, contentType)
	if err != nil {
		d.core.Fail(err)
		return detached
	}
	id := 1
	for _, note := range root.Children() {
		if word(note) == kind {
			id = max(id, number(note, "id")+1)
		}
	}

	reference := func(b *builder, element *xmltree.Node) *xmltree.Node {
		run, props := b.el("r"), b.el("rPr")
		props.Append(b.el("rStyle", "val", referenceStyle))
		run.Append(props, element)
		return run
	}
	note, content, properties := b.el(kind, "id", strconv.Itoa(id)), b.el("p"), b.el("pPr")
	properties.Append(b.el("pStyle", "val", textStyle))
	space, text := b.el("r"), b.el("t")
	text.SetAttr("xml:space", "preserve")
	text.Append(xmltree.NewText(" "))
	space.Append(text)
	content.Append(properties, reference(b, b.el(kind+"Ref")), space)
	note.Append(content)
	root.Append(note)
	d.core.Changed(b.part)

	p.node.Append(reference(p.builder, p.el(kind+"Reference", "id", strconv.Itoa(id))))
	d.core.Changed(p.part)
	return &paragraph{builder: b, node: content}
}
