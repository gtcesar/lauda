package odt

// Links, bookmarks, footnotes and endnotes. In OpenDocument they all sit in the
// text itself: a note carries its own content where its number appears.

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/document"
	"github.com/gtcesar/lauda/internal/xmltree"
)

// ensureStyle creates a style the editors have built in, if the document lacks
// it, and returns its name.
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

// AddLink appends clickable text. Without a style of its own it gets the
// "Internet link" style of the document.
func (p *paragraph) AddLink(target, text string, style ...lauda.TextStyle) lauda.Paragraph {
	p.doc.core.Writing(p.node)
	anchor, address, err := document.Link(target)
	if err != nil {
		p.doc.core.Fail(err)
		return p.AddText(text, style...)
	}
	if anchor != "" {
		address = "#" + anchor
	}
	for node := p.node; node != nil; node = node.Parent() {
		if textName(node) == "a" {
			p.refused = "a link"
			return p
		}
	}
	link := p.el("text:a", "xlink:type", "simple", "xlink:href", address)
	s := document.First(style)
	if s.Style == "" {
		name, err := p.doc.ensureStyle(lauda.NamedStyle{
			Name: "Internet link", Character: true,
			Text: lauda.TextStyle{Color: "0563C1", Underline: true},
		})
		if err != nil {
			p.doc.core.Fail(err)
			return p
		}
		link.SetAttr("text:style-name", name)
		link.SetAttr("text:visited-style-name", name)
	}
	p.node.Append(link)
	(&paragraph{builder: p.builder, node: link}).AddText(text, s)
	return p
}

// readBookmarks collects the bookmark names in use.
func (d *Document) readBookmarks() error {
	stories, err := dialect{d}.Stories()
	if err != nil {
		return err
	}
	d.bookmarks, d.tocNumber = map[string]bool{}, 0
	for _, part := range stories {
		tree, err := d.core.Tree(part)
		if err != nil {
			return err
		}
		tree.Root().Walk(func(node *xmltree.Node) bool {
			if name := textName(node); name == "bookmark" || name == "bookmark-start" {
				value, _ := node.Attr(node.Name().Prefix + ":name")
				d.bookmarks[strings.ToLower(value)] = true
			}
			return true
		})
	}
	return nil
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
	if err != nil {
		p.doc.core.Fail(err)
		return p
	}
	p.doc.bookmarks[strings.ToLower(name)] = true
	p.node.Append(p.el("text:bookmark", "text:name", name))
	p.doc.core.Changed(p.part)
	return p
}

// AddFootnote adds a note at the foot of the page.
func (p *paragraph) AddFootnote() lauda.Paragraph { return p.note("footnote", "ftn", "Footnote") }

// AddEndnote adds a note at the end of the document.
func (p *paragraph) AddEndnote() lauda.Paragraph { return p.note("endnote", "edn", "Endnote") }

// note writes the note where its number appears and returns its paragraph.
func (p *paragraph) note(class, prefix, styleName string) lauda.Paragraph {
	p.doc.core.Writing(p.node)
	// Returned on failure, so that chained calls still work.
	detached := &paragraph{builder: p.builder, node: p.el("text:p")}
	inNote := false
	for node := p.node; node != nil; node = node.Parent() {
		inNote = inNote || textName(node) == "note" || node.Is("office:annotation")
	}
	if p.part != contentName || inNote {
		p.doc.core.Fail(fmt.Errorf("%w: note outside the body", lauda.ErrUnsupported))
		return detached
	}
	style, err := p.doc.ensureStyle(lauda.NamedStyle{Name: styleName, Text: lauda.TextStyle{Size: 9}})
	if err != nil {
		p.doc.core.Fail(err)
		return detached
	}

	// The number shown is kept up to date by the editor.
	number, ids := 1, map[string]bool{}
	p.root.Walk(func(node *xmltree.Node) bool {
		if textName(node) == "note" {
			id, _ := node.Attr("text:id")
			ids[id] = true
			if kind, _ := node.Attr("text:note-class"); kind == class {
				number++
			}
		}
		return true
	})
	n := 1
	for ids[prefix+strconv.Itoa(n)] {
		n++
	}

	note := p.el("text:note", "text:id", prefix+strconv.Itoa(n), "text:note-class", class)
	citation, body := p.el("text:note-citation"), p.el("text:note-body")
	citation.Append(xmltree.NewText(strconv.Itoa(number)))
	content := p.el("text:p", "text:style-name", style)
	body.Append(content)
	note.Append(citation, body)
	p.node.Append(note)
	p.doc.core.Changed(p.part)
	// A space apart from the number, as in .docx.
	added := &paragraph{builder: p.builder, node: content}
	added.AddText(" ")
	return added
}
