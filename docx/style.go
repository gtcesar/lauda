package docx

// Named styles live in word/styles.xml. A paragraph refers to a style by its
// id, which is not always the name seen in the editor: a translated Word keeps
// the name "heading 1" with an id such as "Ttulo1". Both are accepted here.

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/document"
	"github.com/gtcesar/lauda/internal/xmltree"
)

const stylesType = "application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"

// The order the schema requires inside w:rPr.
var textOrder = strings.Fields(`rStyle rFonts b bCs i iCs caps smallCaps strike dstrike outline
	shadow emboss imprint noProof snapToGrid vanish webHidden color spacing w kern position sz szCs
	highlight u effect bdr shd fitText vertAlign rtl cs em lang eastAsianLayout specVanish oMath`)

// styleEntry is one w:style of the document.
type styleEntry struct {
	lauda.StyleInfo
	node      *xmltree.Node
	stamp     uint64 // of the node when this was read
	isDefault bool
}

// stylesPart returns the name of the styles part, creating it when create is true.
func (d *Document) stylesPart(create bool) (string, error) {
	return d.linkedPart("styles", stylesType, create)
}

// linkedPart finds a part the main one has only once, such as the styles.
func (d *Document) linkedPart(name, contentType string, create bool) (string, error) {
	rels, err := d.core.Package.Relationships(d.mainPart)
	if err != nil {
		return "", err
	}
	for _, r := range rels {
		if strings.HasSuffix(r.Type, "/"+name) && !r.External {
			return d.core.Package.Name(resolve(d.mainPart, r)), nil
		}
	}
	if !create {
		return "", nil
	}
	part, err := d.newPart(name, contentType, header+`<w:`+name+` xmlns:w="`+transitional+`"></w:`+name+`>`)
	if err != nil {
		return "", err
	}
	_, err = d.core.Package.AddRelationship(d.mainPart, relationships+"/"+name, relative(d.mainPart, part))
	return part, err
}

// styleList reads the styles of the document.
func (d *Document) styleList() ([]styleEntry, error) {
	part, err := d.stylesPart(false)
	if err != nil || part == "" {
		return nil, err
	}
	tree, err := d.core.Tree(part)
	if err != nil {
		return nil, err
	}
	// The list made before is good until a style comes, goes or changes. A long
	// document asks for it once for each paragraph.
	root := tree.Root()
	if kept := &d.listed; kept.from == root && kept.stamp == root.Stamp() &&
		!slices.ContainsFunc(kept.list, func(s styleEntry) bool { return s.node.Stamp() != s.stamp }) {
		return kept.list, nil
	}
	var list []styleEntry
	for _, node := range root.Children() {
		if word(node) != "style" {
			continue
		}
		kind := attribute(node, "type")
		if kind != "" && kind != "paragraph" && kind != "character" {
			continue // table and numbering styles
		}
		entry := styleEntry{node: node, stamp: node.Stamp()}
		entry.ID = attribute(node, "styleId")
		entry.Name = attribute(childNamed(node, "name"), "val")
		entry.Character = kind == "character"
		value := attribute(node, "default")
		entry.isDefault = value == "1" || value == "true" || value == "on"
		list = append(list, entry)
	}
	paragraphs := map[string]styleEntry{}
	for _, s := range list {
		if !s.Character {
			paragraphs[s.ID] = s
		}
	}
	d.listed.from, d.listed.stamp, d.listed.list, d.listed.paragraphs = root, root.Stamp(), list, paragraphs
	return list, nil
}

// paragraphStyles is the paragraph styles of styleList by their id. It is not
// to be changed.
func (d *Document) paragraphStyles() (map[string]styleEntry, error) {
	if _, err := d.styleList(); err != nil {
		return nil, err
	}
	return d.listed.paragraphs, nil
}

// attribute reads an attribute by its local name; "" if the node has none.
func attribute(node *xmltree.Node, name string) string {
	if node != nil {
		value, _ := node.AttrLocal(name)
		return value
	}
	return ""
}

// Word knows its own headings by the names "heading 1" to "heading 9", and
// shows them with a capital, as they are named in a .odt.
var builtInHeading = regexp.MustCompile(`(?i)^heading [1-9]$`)

// shownName is the name of a style as given to the caller.
func shownName(s styleEntry) string {
	if !s.Character && builtInHeading.MatchString(s.Name) {
		return "H" + s.Name[1:]
	}
	return s.Name
}

// findStyle looks for a style by id and then by name, ignoring case.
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

// styleRef returns the id to write for a style. A missing one is reported on Save.
func (b *builder) styleRef(name string, character bool) (string, bool) {
	s, err := b.doc.findStyle(name, character)
	if err == nil && s == nil {
		err = fmt.Errorf("%w: %q", lauda.ErrUnknownStyle, name)
	}
	if err != nil {
		b.doc.core.Fail(err)
		return "", false
	}
	return s.ID, true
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
		infos[i].Name = shownName(s)
	}
	return infos, nil
}

// DefineStyle stores a style in the document. A style of the same name and kind
// is replaced and keeps its id, so the paragraphs that use it follow.
func (d *Document) DefineStyle(style lauda.NamedStyle) error {
	if strings.TrimSpace(style.Name) == "" || style.Level < 0 || style.Level > 9 {
		return fmt.Errorf("%w: empty name or level outside 0 to 9", lauda.ErrInvalidStyle)
	}
	if err := document.CheckNamed(style); err != nil {
		return err
	}
	part, err := d.stylesPart(true)
	if err != nil {
		return err
	}
	b, root, err := d.builder(part)
	if err != nil {
		return err
	}
	old, err := d.findStyle(style.Name, style.Character)
	if err != nil {
		return err
	}
	list, err := d.styleList()
	if err != nil {
		return err
	}

	kind := "paragraph"
	if style.Character {
		kind = "character"
	}
	var id string
	if old != nil {
		id = old.ID
	} else {
		id = newStyleID(style.Name, root)
	}
	node := b.el("style", "type", kind, "styleId", id)
	if old != nil && old.isDefault {
		node.SetAttr(b.prefix+"default", "1")
	}
	name := style.Name
	if old != nil {
		name = old.Name
	} else if !style.Character && builtInHeading.MatchString(name) {
		name = strings.ToLower(name)
	}
	node.Append(b.el("name", "val", name))

	// A style refers to others by id; "itself" is common for Next.
	reference := func(element, target string) error {
		if target == "" {
			return nil
		}
		if strings.EqualFold(target, style.Name) {
			node.Append(b.el(element, "val", id))
			return nil
		}
		s, err := d.findStyle(target, style.Character)
		if err != nil {
			return err
		}
		if s == nil {
			return fmt.Errorf("%w: %q", lauda.ErrUnknownStyle, target)
		}
		node.Append(b.el(element, "val", s.ID))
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
	if basedOn == "" {
		for _, s := range list {
			if s.isDefault && s.Character == style.Character && !inherits(list, s.ID, id) {
				basedOn = s.ID
			}
		}
	}
	if err := reference("basedOn", basedOn); err != nil {
		return err
	}
	if err := reference("next", style.Next); err != nil {
		return err
	}
	node.Append(b.el("qFormat")) // shown in the style gallery of the editor

	// Inside a style the references to other styles are the elements above.
	paragraph, text := style.Paragraph, style.Text
	paragraph.Style, text.Style = "", ""
	if !style.Character {
		props := b.paragraphProps(paragraph)
		if style.Level > 0 {
			props.Append(b.el("outlineLvl", "val", strconv.Itoa(style.Level-1)))
		}
		appendIfFilled(node, props)
	}
	appendIfFilled(node, b.textProps(text))

	if old != nil {
		old.node.ReplaceWith(node)
	} else {
		root.Append(node)
	}
	d.core.Changed(part)
	return nil
}

// newStyleID makes an id from the name, without spaces and not yet used by any
// style of the part, those of tables and numbering included.
func newStyleID(name string, root *xmltree.Node) string {
	base := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		return -1
	}, name)
	if base == "" {
		base = "Style"
	}
	id := base
	taken := func(s *xmltree.Node) bool {
		return word(s) == "style" && strings.EqualFold(attribute(s, "styleId"), id)
	}
	for n := 2; slices.ContainsFunc(root.Children(), taken); n++ {
		id = base + strconv.Itoa(n)
	}
	return id
}

// SetDefaultText sets the formatting of all text that says nothing else, such
// as the font and size of the document. Styles of the document still win.
func (d *Document) SetDefaultText(style lauda.TextStyle) error {
	if err := document.CheckText(style); err != nil {
		return err
	}
	part, err := d.stylesPart(true)
	if err != nil {
		return err
	}
	b, root, err := d.builder(part)
	if err != nil {
		return err
	}
	child := func(parent *xmltree.Node, name string, predecessors ...string) *xmltree.Node {
		node := childNamed(parent, name)
		if node == nil {
			node = b.el(name)
			document.InsertAfterAny(parent, node, predecessors)
		}
		return node
	}
	// w:docDefaults comes first in the part, and w:rPrDefault first inside it.
	props := child(child(child(root, "docDefaults"), "rPrDefault"), "rPr")
	style.Style = ""
	for _, property := range b.textProps(style).Children() {
		name := property.Name().Local
		for _, rival := range rivals[name] {
			if old := childNamed(props, rival); old != nil {
				old.Remove()
			}
		}
		if old := childNamed(props, name); old != nil {
			old.ReplaceWith(property)
			continue
		}
		document.InsertAfterAny(props, property, textOrder[:slices.Index(textOrder, name)])
	}
	d.core.Changed(part)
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
	// "heading 1" is the built in name Word recognises in any language.
	name := "heading " + strconv.Itoa(level)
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
	return c.AddParagraph(lauda.ParagraphStyle{Style: name}).AddText(text)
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
				next = attribute(childNamed(s.node, "basedOn"), "val")
			}
		}
		from = next
	}
	return false
}
