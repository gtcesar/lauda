package docx

// How WordprocessingML stores text: paragraphs (w:p) made of runs (w:r) whose
// characters live in w:t elements.

import (
	"slices"
	"strings"

	"github.com/gtcesar/lauda/internal/document"
	"github.com/gtcesar/lauda/internal/xmltree"
)

// Elements are recognised by namespace, not by prefix: a producer may use any.
var wordNamespaces = map[string]bool{
	"http://schemas.openxmlformats.org/wordprocessingml/2006/main": true,
	"http://purl.oclc.org/ooxml/wordprocessingml/main":             true,
}

const compatibilityNamespace = "http://schemas.openxmlformats.org/markup-compatibility/2006"

// Parts linked from the main document that also hold paragraphs, in the order
// they are read. The suffix is common to the transitional and strict variants.
var storyOrder = []string{"/header", "/document", "/footer", "/footnotes", "/endnotes", "/comments"}

var spaces = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ")

// dialect teaches the shared text code how to read this format.
type dialect struct{ doc *Document }

// word returns the local name of a WordprocessingML element, or "".
func word(node *xmltree.Node) string {
	if node.Kind() != xmltree.ElementKind || !wordNamespaces[node.Namespace()] {
		return ""
	}
	return node.Name().Local
}

func (d dialect) Stories() ([]string, error) {
	rels, err := d.doc.core.Package.Relationships(d.doc.mainPart)
	if err != nil {
		return nil, err
	}
	var stories []string
	// A relationship may point back to the body, which is read only once.
	seen := map[string]bool{d.doc.mainPart: true}
	for _, kind := range storyOrder {
		if kind == "/document" {
			stories = append(stories, d.doc.mainPart)
			continue
		}
		for _, r := range rels {
			name := d.doc.core.Package.Name(resolve(d.doc.mainPart, r))
			if strings.HasSuffix(r.Type, kind) && d.doc.core.Package.Has(name) && !seen[name] {
				seen[name] = true
				stories = append(stories, name)
			}
		}
	}
	return stories, nil
}

func (dialect) IsParagraph(node *xmltree.Node) bool { return word(node) == "p" }

// Deleted and moved away text of tracked changes is not part of the document,
// and neither are the special notes that only draw the line above the notes.
func (dialect) Skip(node *xmltree.Node) bool {
	name := word(node)
	if name == "footnote" || name == "endnote" {
		kind := attribute(node, "type")
		return kind != "" && kind != "normal"
	}
	return name == "del" || name == "moveFrom"
}

// mc:Fallback repeats a text box for programs that do not support the new form.
func (dialect) Duplicate(node *xmltree.Node) bool {
	return node.Name().Local == "Fallback" && node.Namespace() == compatibilityNamespace
}

// Nothing in a .docx expands much when read.
func (dialect) Check(*xmltree.Node) error { return nil }

func (d dialect) Pieces(paragraph *xmltree.Node) []document.Piece {
	var pieces []document.Piece
	duplicate := false // inside content repeated for older programs
	var walk func(node *xmltree.Node)
	walk = func(node *xmltree.Node) {
		for _, child := range node.Children() {
			if child.Kind() != xmltree.ElementKind || d.Skip(child) {
				continue
			}
			if d.Duplicate(child) && !duplicate {
				// A mark cannot start in one copy and end in the other.
				pieces = append(pieces, document.Piece{Text: document.Barrier})
				duplicate = true
				walk(child)
				duplicate = false
				pieces = append(pieces, document.Piece{Text: document.Barrier})
				continue
			}
			switch word(child) {
			case "p": // a paragraph inside a text box is read on its own
			case "t":
				for _, text := range child.Children() {
					if text.Kind() == xmltree.TextKind {
						// Literal line breaks in the file are only white space;
						// real breaks are w:br elements.
						content := spaces.Replace(text.Text())
						pieces = append(pieces, document.Piece{Node: text, Text: content, Duplicate: duplicate})
					}
				}
			case "tab":
				// w:tab also appears in paragraph properties, as a tab stop.
				if word(node) == "r" {
					pieces = append(pieces, document.Piece{Text: "\t", Duplicate: duplicate})
				}
			case "br", "cr":
				pieces = append(pieces, document.Piece{Text: "\n", Duplicate: duplicate})
			case "fldChar":
				// The limit of a field: a mark cannot cross it.
				pieces = append(pieces, document.Piece{Text: document.Barrier})
			case "instrText", "rPr", "pPr":
			default:
				walk(child)
			}
		}
	}
	walk(paragraph)
	return pieces
}

// Write puts the value in the w:t that holds the node. A line break or a tab
// closes that w:t, adds w:br or w:tab and opens another one, in the same run.
func (dialect) Write(node *xmltree.Node, value string) {
	element := node.Parent()
	prefix := element.Name().Prefix
	if prefix != "" {
		prefix += ":"
	}
	value = strings.ReplaceAll(strings.ReplaceAll(value, "\r\n", "\n"), "\r", "\n")

	// Without this attribute Word drops spaces at the edges.
	preserve := func(t *xmltree.Node) {
		if all := t.Text(); all != strings.TrimSpace(all) {
			t.SetAttr("xml:space", "preserve")
		}
	}

	// Without separators only the text node changes, keeping its neighbours.
	if !strings.ContainsAny(value, "\n\t") {
		node.SetText(value)
		preserve(element)
		return
	}

	// What follows the node inside the same w:t, such as a comment or more
	// text, moves to the last w:t created.
	var rest []*xmltree.Node
	if children := element.Children(); slices.Index(children, node) >= 0 {
		rest = children[slices.Index(children, node)+1:]
	}
	for _, child := range rest {
		child.Remove()
	}

	last, text := element, node
	add := func(next *xmltree.Node) {
		last.InsertAfter(next)
		last = next
	}
	for {
		cut := strings.IndexAny(value, "\n\t")
		if cut < 0 {
			break
		}
		text.SetText(value[:cut])
		preserve(last)
		separator := "br"
		if value[cut] == '\t' {
			separator = "tab"
		}
		add(xmltree.NewElement(prefix + separator))
		add(xmltree.NewElement(prefix + "t"))
		text = xmltree.NewText("")
		last.Append(text)
		value = value[cut+1:]
	}
	text.SetText(value)
	last.Append(rest...)
	preserve(last)
}
