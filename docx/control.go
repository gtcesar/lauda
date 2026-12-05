package docx

// Content controls (w:sdt): fields of a form, with a tag and a title chosen by
// whoever built the template. OpenDocument has nothing equivalent, so they are
// offered only here.

import (
	"fmt"
	"slices"
	"strings"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/xmltree"
)

// ControlType says what kind of content control it is. A file may hold one that
// is not listed here.
type ControlType string

const (
	ControlRichText             ControlType = "richText"
	ControlText                 ControlType = "text"
	ControlDate                 ControlType = "date"
	ControlComboBox             ControlType = "comboBox"
	ControlDropDownList         ControlType = "dropDownList"
	ControlPicture              ControlType = "picture"
	ControlCheckbox             ControlType = "checkbox"
	ControlDocPartObj           ControlType = "docPartObj" // such as a table of contents
	ControlDocPartList          ControlType = "docPartList"
	ControlGroup                ControlType = "group"
	ControlCitation             ControlType = "citation"
	ControlEquation             ControlType = "equation"
	ControlBibliography         ControlType = "bibliography"
	ControlRepeatingSection     ControlType = "repeatingSection"
	ControlRepeatingSectionItem ControlType = "repeatingSectionItem"
)

// Control is a content control of the document.
type Control struct {
	Tag   string // name for programs
	Title string // name shown in Word
	Type  ControlType
	Text  string // current value; empty while it shows the placeholder
}

// The elements of w:sdtPr that say what kind of control it is have the names of
// the types.
var controlTypes = []ControlType{
	ControlText, ControlDate, ControlComboBox, ControlDropDownList, ControlPicture, ControlCheckbox,
	ControlRichText, ControlDocPartObj, ControlDocPartList, ControlGroup, ControlCitation,
	ControlEquation, ControlBibliography, ControlRepeatingSection, ControlRepeatingSectionItem,
}

// The kinds whose value is plain text.
var textControls = []ControlType{ControlRichText, ControlText, ControlDate, ControlComboBox, ControlDropDownList}

type control struct {
	part                 string
	properties, contents *xmltree.Node
	duplicate            bool // the copy kept for older programs
	Control
}

// controls finds the content controls of every story, in reading order.
func (d *Document) controls() ([]control, error) {
	stories, err := dialect{d}.Stories()
	if err != nil {
		return nil, err
	}
	var found []control
	for _, part := range stories {
		tree, err := d.core.Tree(part)
		if err != nil {
			return nil, err
		}
		tree.Root().Walk(func(node *xmltree.Node) bool {
			if word(node) != "sdt" {
				return true
			}
			c := control{part: part, properties: childNamed(node, "sdtPr"), contents: childNamed(node, "sdtContent"), duplicate: repeated(node)}
			if c.contents == nil {
				return true
			}
			c.Type = ControlRichText // a control that names no type
			if c.properties != nil {
				c.Tag = attribute(childNamed(c.properties, "tag"), "val")
				c.Title = attribute(childNamed(c.properties, "alias"), "val")
				for _, child := range c.properties.Children() {
					// Check boxes come from a later version, in another namespace.
					if kind := ControlType(child.Name().Local); slices.Contains(controlTypes, kind) {
						c.Type = kind
					}
				}
			}
			if c.properties == nil || childNamed(c.properties, "showingPlcHdr") == nil {
				c.Text = d.contentText(c.contents)
			}
			found = append(found, c)
			return true
		})
	}
	return found, nil
}

// contentText joins the text of the content of a control, a paragraph a line.
func (d *Document) contentText(contents *xmltree.Node) string {
	var lines []string
	contents.Walk(func(node *xmltree.Node) bool {
		if word(node) == "p" {
			lines = append(lines, d.core.PlainText(node))
			return false
		}
		return true
	})
	if len(lines) == 0 { // the control sits inside a paragraph
		return d.core.PlainText(contents)
	}
	return strings.Join(lines, "\n")
}

// Controls lists the content controls of the document.
func (d *Document) Controls() ([]Control, error) {
	found, err := d.controls()
	if err != nil {
		return nil, err
	}
	var controls []Control
	for _, c := range found {
		if !c.duplicate {
			controls = append(controls, c.Control)
		}
	}
	return controls, nil
}

// SetControl writes the value in every content control whose tag or title is
// name and returns how many were filled. It fills text, date and list
// controls; the others, and controls bound to data kept elsewhere in the file,
// give ErrUnsupported, and then nothing is changed.
func (d *Document) SetControl(name, value string) (int, error) {
	found, err := d.controls()
	if err != nil {
		return 0, err
	}
	var wanted []control
	for _, c := range found {
		if name == "" || (c.Tag != name && c.Title != name) {
			continue
		}
		reason := ""
		switch {
		case !slices.Contains(textControls, c.Type):
			reason = "of type " + string(c.Type)
		case c.properties != nil && childNamed(c.properties, "dataBinding") != nil:
			// Word would put the bound data back over the value.
			reason = "is bound to data"
		case !fillable(c.contents):
			reason = "holds a table or another control"
		case word(c.contents.Parent().Parent()) == "tr" && childNamed(c.contents, "tc") == nil:
			reason = "has no cell"
		}
		if reason != "" {
			return 0, fmt.Errorf("%w: control %q %s", lauda.ErrUnsupported, name, reason)
		}
		wanted = append(wanted, c)
	}
	count := 0
	for _, c := range wanted {
		if err := d.fillControl(c, value); err != nil {
			return 0, err
		}
		d.core.Changed(c.part)
		if !c.duplicate {
			count++
		}
	}
	return count, nil
}

// fillable reports whether the content is a single place for text: runs,
// paragraphs or one table cell.
func fillable(contents *xmltree.Node) bool {
	ok, rows, cells := true, 0, 0
	contents.Walk(func(node *xmltree.Node) bool {
		switch word(node) {
		case "sdt", "tbl":
			if node != contents {
				ok = false
			}
		case "tr":
			rows++
		case "tc":
			cells++
		}
		return true
	})
	return ok && rows == 0 && cells <= 1
}

// blockLevel reports whether the content of a control stands among paragraphs,
// not inside one.
func blockLevel(contents *xmltree.Node) bool {
	node := contents.Parent()
	for node != nil && (word(node) == "sdt" || word(node) == "sdtContent") {
		node = node.Parent()
	}
	if node == nil {
		return false
	}
	switch word(node) {
	case "body", "tc", "hdr", "ftr", "txbxContent", "footnote", "endnote", "comment", "docPartBody":
		return true
	}
	return false
}

// fillControl replaces the content with one run, keeping the first formatting.
func (d *Document) fillControl(c control, value string) error {
	b, _, err := d.builder(c.part)
	if err != nil {
		return err
	}
	placeholder := c.properties != nil && childNamed(c.properties, "showingPlcHdr") != nil

	// Where the run goes: a paragraph of the content, or the content itself.
	target := c.contents
	if cell := childNamed(target, "tc"); cell != nil {
		target = cell
	}
	if p := childNamed(target, "p"); p != nil {
		for _, child := range target.Children() {
			if child != p && word(child) != "tcPr" {
				child.Remove()
			}
		}
		target = p
	} else if word(target) == "tc" || blockLevel(c.contents) {
		// Runs may not sit there by themselves.
		for _, child := range target.Children() {
			if word(child) != "tcPr" {
				child.Remove()
			}
		}
		p = b.el("p")
		target.Append(p)
		target = p
	}

	// The formatting of the text there, unless it is the grey of a placeholder,
	// in which case the one chosen for the control.
	var format *xmltree.Node
	if placeholder {
		if c.properties != nil {
			format = childNamed(c.properties, "rPr")
		}
		childNamed(c.properties, "showingPlcHdr").Remove()
	} else {
		target.Walk(func(node *xmltree.Node) bool {
			if format == nil && word(node) == "r" {
				format = childNamed(node, "rPr")
			}
			return format == nil
		})
	}
	// The date picked before no longer matches the new text.
	if c.properties != nil {
		if date := childNamed(c.properties, "date"); date != nil {
			for _, a := range date.Attrs() {
				if a.Name.Local == "fullDate" {
					date.RemoveAttr(a.Name.String())
				}
			}
		}
	}

	run := b.el("r")
	if format != nil {
		run.Append(format.Clone())
	}
	t, content := b.el("t"), xmltree.NewText("")
	t.Append(content)
	run.Append(t)
	for _, child := range target.Children() {
		if word(child) != "pPr" && word(child) != "tcPr" {
			child.Remove()
		}
	}
	target.Append(run)
	dialect{d}.Write(content, value)
	return nil
}
