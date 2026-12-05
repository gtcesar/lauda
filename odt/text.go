package odt

// How OpenDocument stores text: paragraphs (text:p) and headings (text:h) with
// the characters written directly inside them and inside spans.

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/document"
	"github.com/gtcesar/lauda/internal/xmltree"
)

const textNamespace = "urn:oasis:names:tc:opendocument:xmlns:text:1.0"

var whiteSpace = regexp.MustCompile(`[ \t\r\n]+`)

// maxSpaces is how many spaces written as a count a part may expand to. No real
// document gets near it; a hostile one could ask for billions.
const maxSpaces = 1 << 20

// spaces returns the count of a <text:s/>, never more than one past the limit.
func spaces(node *xmltree.Node) int {
	for _, a := range node.Attrs() {
		if a.Name.Local == "c" {
			n, err := strconv.Atoi(a.Value)
			if errors.Is(err, strconv.ErrRange) && !strings.HasPrefix(a.Value, "-") {
				return maxSpaces + 1
			}
			if err == nil && n > 0 {
				return min(n, maxSpaces+1)
			}
		}
	}
	return 1
}

// Check adds up the spaces of a part, so that reading it fails instead of
// returning less text.
func (dialect) Check(root *xmltree.Node) error {
	total := 0
	root.Walk(func(node *xmltree.Node) bool {
		if textName(node) == "s" && total <= maxSpaces {
			total += spaces(node)
		}
		return true
	})
	if total > maxSpaces {
		return fmt.Errorf("%w: more than %d spaces", lauda.ErrTooLarge, maxSpaces)
	}
	return nil
}

// collapse applies the OpenDocument rule: any run of white space in the file
// counts as a single space.
func collapse(text string) string { return whiteSpace.ReplaceAllString(text, " ") }

// dialect teaches the shared text code how to read this format.
type dialect struct{ doc *Document }

// textName returns the local name of an element of the text namespace, or "".
func textName(node *xmltree.Node) string {
	if node.Kind() != xmltree.ElementKind || node.Namespace() != textNamespace {
		return ""
	}
	return node.Name().Local
}

// Headers and footers live in the master pages of styles.xml.
func (d dialect) Stories() ([]string, error) {
	stories := []string{contentPart}
	if d.doc.core.Package.Has("styles.xml") {
		stories = append(stories, "styles.xml")
	}
	return stories, nil
}

func (dialect) IsParagraph(node *xmltree.Node) bool {
	name := textName(node)
	return name == "p" || name == "h"
}

// Deleted text of tracked changes is kept apart and is not part of the document.
func (dialect) Skip(node *xmltree.Node) bool { return textName(node) == "tracked-changes" }

func (dialect) Duplicate(*xmltree.Node) bool { return false }

func (dialect) Pieces(paragraph *xmltree.Node) []document.Piece {
	var pieces []document.Piece
	separator := func(text string) {
		pieces = append(pieces, document.Piece{Text: text})
	}
	var walk func(node *xmltree.Node)
	walk = func(node *xmltree.Node) {
		for _, child := range node.Children() {
			if child.Kind() == xmltree.TextKind {
				pieces = append(pieces, document.Piece{Node: child, Text: collapse(child.Text())})
				continue
			}
			switch textName(child) {
			case "s": // a run of spaces: <text:s text:c="3"/>
				separator(strings.Repeat(" ", min(spaces(child), maxSpaces)))
			case "tab":
				separator("\t")
			case "line-break":
				separator("\n")
			case "span", "a", "meta", "meta-field", "ruby", "ruby-base":
				walk(child)
			case "note", "": // notes, frames and comments hold their own paragraphs
			default: // fields such as page number or date read as they show
				if shown := child.Text(); shown != "" {
					separator(shown)
				}
			}
		}
	}
	walk(paragraph)
	return pieces
}

// Write replaces the text node. OpenDocument collapses white space, so line
// breaks, tabs and extra spaces have to become elements.
func (dialect) Write(node *xmltree.Node, value string) {
	// The text namespace prefix used by this document.
	prefix := "text:"
	for parent := node.Parent(); parent != nil; parent = parent.Parent() {
		if textName(parent) != "" {
			prefix = parent.Name().Prefix + ":"
			break
		}
	}
	value = strings.ReplaceAll(strings.ReplaceAll(value, "\r\n", "\n"), "\r", "\n")

	var nodes []*xmltree.Node
	var text strings.Builder
	flush := func() {
		if text.Len() > 0 {
			nodes = append(nodes, xmltree.NewText(text.String()))
			text.Reset()
		}
	}
	element := func(name string) *xmltree.Node {
		flush()
		n := xmltree.NewElement(prefix + name)
		nodes = append(nodes, n)
		return n
	}
	for i := 0; i < len(value); i++ {
		switch c := value[i]; c {
		case '\n':
			element("line-break")
		case '\t':
			element("tab")
		case ' ':
			// A single space between words is kept as it is.
			run := 1
			for i+run < len(value) && value[i+run] == ' ' {
				run++
			}
			atEdge := i == 0 || i+run == len(value) || value[i-1] == '\n' || value[i-1] == '\t'
			if !atEdge {
				text.WriteByte(' ')
				i++
				run--
			}
			if run > 0 {
				element("s").SetAttr(prefix+"c", strconv.Itoa(run))
				i += run - 1
			} else {
				i--
			}
		default:
			text.WriteByte(c)
		}
	}
	flush()

	if len(nodes) == 0 {
		node.SetText("")
		return
	}
	node.ReplaceWith(nodes...)
}
