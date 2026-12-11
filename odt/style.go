package odt

// Named styles live in office:styles of styles.xml. A style has a name without
// spaces, such as "Heading_20_1", and a display name, "Heading 1".

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/document"
	"github.com/gtcesar/lauda/internal/xmltree"
)

type styleEntry struct {
	lauda.StyleInfo
	node  *xmltree.Node
	level int // outline level of a heading style
}

func (d *Document) styleList() ([]styleEntry, error) {
	if !d.core.Package.Has(stylesName) {
		return nil, nil
	}
	tree, err := d.core.Tree(stylesName)
	if err != nil {
		return nil, err
	}
	styles := childElement(tree.Root(), "office:styles")
	if styles == nil {
		return nil, nil
	}
	// Everything here comes from the attributes of the styles: the list made
	// before is good until one of them changes. A long document asks for it
	// once for each paragraph.
	if kept := d.listed; kept.from == styles && kept.stamp == styles.Stamp() {
		return kept.list, nil
	}
	var list []styleEntry
	for _, node := range styles.Children() {
		if !node.Is("style:style") {
			continue
		}
		family, _ := node.Attr("style:family")
		if family != "paragraph" && family != "text" {
			continue
		}
		entry := styleEntry{node: node}
		entry.ID, _ = node.Attr("style:name")
		if entry.Name, _ = node.Attr("style:display-name"); entry.Name == "" {
			entry.Name = entry.ID
		}
		entry.Character = family == "text"
		level, _ := node.Attr("style:default-outline-level")
		entry.level, _ = strconv.Atoi(level)
		list = append(list, entry)
	}
	inheritLevels(list)
	d.listed.from, d.listed.stamp, d.listed.list = styles, styles.Stamp(), list
	return list, nil
}

// inheritLevels gives each paragraph style that says nothing about the outline
// the level of the nearest parent that does.
func inheritLevels(list []styleEntry) {
	byID := map[string]*xmltree.Node{}
	for _, s := range list {
		if !s.Character {
			byID[s.ID] = s.node
		}
	}
	for i := range list {
		seen := map[*xmltree.Node]bool{}
		for node := byID[list[i].ID]; !list[i].Character && node != nil && !seen[node]; {
			seen[node] = true
			// An empty level says it is not a heading.
			if level, ok := node.Attr("style:default-outline-level"); ok {
				list[i].level, _ = strconv.Atoi(level)
				break
			}
			parent, _ := node.Attr("style:parent-style-name")
			node = byID[parent]
		}
	}
}

// findStyle looks for a style by name and then by display name, ignoring case.
func (d *Document) findStyle(name string, character bool) (*styleEntry, error) {
	list, err := d.styleList()
	if err != nil {
		return nil, err
	}
	for _, matches := range []func(styleEntry) bool{
		func(s styleEntry) bool { return s.ID == name },
		func(s styleEntry) bool { return strings.EqualFold(s.Name, name) },
	} {
		for _, s := range list {
			if s.Character == character && matches(s) {
				return &s, nil
			}
		}
	}
	return nil, nil
}

// mustStyle is findStyle for content: a missing style is reported on Save.
func (b *builder) mustStyle(name string, character bool) *styleEntry {
	s, err := b.doc.findStyle(name, character)
	if err == nil && s == nil {
		err = fmt.Errorf("%w: %q", lauda.ErrUnknownStyle, name)
	}
	if err != nil {
		b.doc.core.Fail(err)
		return nil
	}
	return s
}

// Styles lists the paragraph and character styles of the document.
func (d *Document) Styles() ([]lauda.StyleInfo, error) {
	list, err := d.styleList()
	if err != nil {
		return nil, err
	}
	infos := make([]lauda.StyleInfo, len(list))
	for i, s := range list {
		infos[i] = s.StyleInfo
	}
	return infos, nil
}

// encodeName turns a display name into a style name, the way OpenDocument
// editors do: other characters become their code between underscores.
func encodeName(display string) string {
	var name strings.Builder
	for i, r := range display {
		if unicode.IsLetter(r) || (i > 0 && (unicode.IsDigit(r) || r == '.' || r == '-')) {
			name.WriteRune(r)
		} else {
			fmt.Fprintf(&name, "_%x_", r)
		}
	}
	return name.String()
}

// automaticNames returns, in lower case, the names the styles made by hand
// formatting take in a family. A named style cannot have one of them.
func (d *Document) automaticNames(family string) (map[string]bool, error) {
	names := map[string]bool{}
	for _, part := range []string{contentName, stylesName} {
		if !d.core.Package.Has(part) {
			continue
		}
		tree, err := d.core.Tree(part)
		if err != nil {
			return nil, err
		}
		automatic := childElement(tree.Root(), "office:automatic-styles")
		if automatic == nil {
			continue
		}
		for _, node := range automatic.Children() {
			if of, _ := node.Attr("style:family"); node.Is("style:style") && of == family {
				name, _ := node.Attr("style:name")
				names[strings.ToLower(name)] = true
			}
		}
	}
	return names, nil
}

// DefineStyle stores a style in the document. A style of the same name and kind
// is replaced and keeps its identifier.
func (d *Document) DefineStyle(style lauda.NamedStyle) error {
	if strings.TrimSpace(style.Name) == "" || style.Level < 0 || style.Level > 9 {
		return fmt.Errorf("%w: empty name or level outside 0 to 9", lauda.ErrInvalidStyle)
	}
	if err := document.CheckNamed(style); err != nil {
		return err
	}
	b, err := d.builder(stylesName)
	if err != nil {
		return err
	}
	styles := b.child(b.root, "office:styles", rootOrder)
	old, err := d.findStyle(style.Name, style.Character)
	if err != nil {
		return err
	}
	list, err := d.styleList()
	if err != nil {
		return err
	}

	family := "paragraph"
	if style.Character {
		family = "text"
	}
	id, display := "", style.Name
	if old != nil {
		id, display = old.ID, old.Name
	} else {
		id = encodeName(style.Name)
		base := id
		taken, err := d.automaticNames(family)
		if err != nil {
			return err
		}
		for _, s := range list {
			taken[strings.ToLower(s.ID)] = true
		}
		for n := 2; taken[strings.ToLower(id)]; n++ {
			id = base + strconv.Itoa(n)
		}
		if d.names != nil {
			d.names[id] = true // so that no style made by hand takes it
		}
	}
	node := b.el("style:style", "style:name", id, "style:family", family)
	if display != id {
		node.SetAttr("style:display-name", display)
	}

	reference := func(attr, target string) error {
		switch {
		case target == "":
			return nil
		case strings.EqualFold(target, style.Name):
			node.SetAttr(attr, id)
			return nil
		}
		s, err := d.findStyle(target, style.Character)
		if err != nil {
			return err
		}
		if s == nil {
			return fmt.Errorf("%w: %q", lauda.ErrUnknownStyle, target)
		}
		node.SetAttr(attr, s.ID)
		return nil
	}
	basedOn := style.BasedOn
	if basedOn != "" {
		parent, err := d.findStyle(basedOn, style.Character)
		if err != nil {
			return err
		}
		if strings.EqualFold(basedOn, style.Name) || (parent != nil && inherits(list, parent.ID, id)) {
			return fmt.Errorf("%w: %q would inherit from itself", lauda.ErrInvalidStyle, style.Name)
		}
	}
	if basedOn == "" && !style.Character && id != "Standard" {
		if standard := b.standard(); !inherits(list, standard, id) {
			basedOn = standard
		}
	}
	if err := reference("style:parent-style-name", basedOn); err != nil {
		return err
	}
	if err := reference("style:next-style-name", style.Next); err != nil {
		return err
	}

	paragraph, text := style.Paragraph, style.Text
	paragraph.Style, text.Style = "", ""
	if !style.Character {
		if style.Level > 0 {
			node.SetAttr("style:default-outline-level", strconv.Itoa(style.Level))
		}
		parent, _ := node.Attr("style:parent-style-name")
		if props := b.paragraphProps(paragraph, b.indentOf(parent)); filled(props) {
			node.Append(props)
		}
	}
	if props := b.textProps(text); len(props.Attrs()) > 0 {
		node.Append(props)
	}

	if old != nil {
		old.node.ReplaceWith(node)
	} else {
		styles.Append(node)
	}
	d.core.Changed(stylesName)
	return nil
}

// SetDefaultText sets the formatting of all text that says nothing else.
func (d *Document) SetDefaultText(style lauda.TextStyle) error {
	if err := document.CheckText(style); err != nil {
		return err
	}
	b, err := d.builder(stylesName)
	if err != nil {
		return err
	}
	styles := b.child(b.root, "office:styles", rootOrder)
	var base *xmltree.Node
	for _, node := range styles.Children() {
		if family, _ := node.Attr("style:family"); node.Is("style:default-style") && family == "paragraph" {
			base = node
		}
	}
	if base == nil {
		base = b.el("style:default-style", "style:family", "paragraph")
		styles.Prepend(base)
	}
	props := b.child(base, "style:text-properties", []string{"paragraph-properties", "text-properties"})
	style.Style = ""
	// The two kinds of capitals are one setting: the last one asked wins.
	if style.Caps {
		props.RemoveAttr("fo:font-variant")
	}
	if style.SmallCaps {
		props.RemoveAttr("fo:text-transform")
	}
	// A line is described by several attributes: those of the old one go.
	if style.Underline || style.UnderlineStyle != lauda.UnderlineDefault {
		props.RemoveAttr("style:text-underline-type")
		props.RemoveAttr("style:text-underline-mode")
	}
	if style.Strike {
		props.RemoveAttr("style:text-line-through-type")
	}
	for _, a := range b.textProps(style).Attrs() {
		props.SetAttr(a.Name.String(), a.Value)
	}
	// A named font would take the place of the family just written.
	if style.Font != "" {
		for _, name := range []string{"style:font-name", "style:font-name-asian", "style:font-name-complex"} {
			props.RemoveAttr(name)
		}
	}
	d.core.Changed(stylesName)
	return nil
}

// Sizes of the headings created by AddHeading, in points, from level 1.
var headingSizes = [9]float64{16, 14, 13, 12, 11, 11, 11, 11, 11}

// AddHeading appends a title.
func (c *container) AddHeading(level int, text string) lauda.Paragraph {
	if level < 1 || level > 9 {
		c.doc.core.Fail(fmt.Errorf("%w: heading of level %d", lauda.ErrInvalidStyle, level))
		return c.AddText(text)
	}
	name := "Heading " + strconv.Itoa(level)
	s, err := c.doc.findStyle(name, false)
	if err == nil && s == nil {
		err = c.doc.DefineStyle(lauda.NamedStyle{
			Name:      name,
			Level:     level,
			Paragraph: lauda.ParagraphStyle{KeepNext: true, SpaceBefore: lauda.Pt(12), SpaceAfter: lauda.Pt(6)},
			Text:      lauda.TextStyle{Bold: true, Size: headingSizes[level-1]},
		})
	}
	if err != nil {
		c.doc.core.Fail(err)
		return c.AddText(text)
	}
	p := c.paragraphElement(lauda.ParagraphStyle{Style: name}, level)
	c.add(p)
	return (&paragraph{builder: c.builder, node: p}).AddText(text)
}

// inherits reports whether the style from is, or is based on, the style id.
func inherits(list []styleEntry, from, id string) bool {
	seen := map[string]bool{}
	for from != "" && !seen[from] {
		if strings.EqualFold(from, id) {
			return true
		}
		seen[from] = true
		next := ""
		for _, s := range list {
			if s.ID == from {
				next, _ = s.node.Attr("style:parent-style-name")
			}
		}
		from = next
	}
	return false
}
