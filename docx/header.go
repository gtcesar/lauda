package docx

// Headers and footers. Each one is a part of its own, with the same content as
// the body, and the section points to it through a relationship.

import (
	"fmt"
	"path"
	"strings"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/xmltree"
)

const (
	headerType   = "application/vnd.openxmlformats-officedocument.wordprocessingml.header+xml"
	footerType   = "application/vnd.openxmlformats-officedocument.wordprocessingml.footer+xml"
	settingsType = "application/vnd.openxmlformats-officedocument.wordprocessingml.settings+xml"
)

// How each kind of page is written in the file.
var pageKinds = map[lauda.PageKind]string{
	lauda.DefaultPages: "default", lauda.FirstPage: "first", lauda.EvenPages: "even",
}

// The settings the schema places before w:evenAndOddHeaders.
var beforeEvenAndOdd = strings.Fields(`writeProtection view zoom removePersonalInformation
	removeDateAndTime doNotDisplayPageBoundaries displayBackgroundShape printPostScriptOverText
	printFractionalCharacterWidth printFormsData embedTrueTypeFonts embedSystemFonts saveSubsetFonts
	saveFormsData mirrorMargins alignBordersAndEdges bordersDoNotSurroundHeader
	bordersDoNotSurroundFooter gutterAtTop hideSpellingErrors hideGrammaticalErrors activeWritingStyle
	proofState formsDesign attachedTemplate linkStyles stylePaneFormatFilter stylePaneSortMethod
	documentType mailMerge revisionView trackRevisions doNotTrackMoves doNotTrackFormatting
	documentProtection autoFormatOverride styleLockTheme styleLockQFSet defaultTabStop autoHyphenation
	consecutiveHyphenLimit hyphenationZone doNotHyphenateCaps showEnvelope summaryLength
	clickAndTypeStyle defaultTableStyle`)

// Header returns the header of the section for a kind of page.
func (s *section) Header(kind ...lauda.PageKind) (lauda.Container, error) {
	return s.story("header", "hdr", headerType, first(kind))
}

// Footer returns the footer of the section for a kind of page.
func (s *section) Footer(kind ...lauda.PageKind) (lauda.Container, error) {
	return s.story("footer", "ftr", footerType, first(kind))
}

// story finds or creates the header or footer part. what is "header" or
// "footer" and element is the root of the part.
func (s *section) story(what, element, contentType string, kind lauda.PageKind) (lauda.Container, error) {
	value, ok := pageKinds[kind]
	if !ok {
		return nil, fmt.Errorf("%w: page kind %d", lauda.ErrInvalidStyle, kind)
	}
	d := s.doc
	b, _, err := d.builder(d.mainPart)
	if err != nil {
		return nil, err
	}
	part, err := s.referenced(what+"Reference", value)
	if err != nil {
		return nil, err
	}
	if part == "" {
		part, err = d.newPart(what, contentType, header+`<w:`+element+` xmlns:w="`+transitional+
			`" xmlns:r="`+relationships+`"><w:p/></w:`+element+`>`)
		if err != nil {
			return nil, err
		}
		id, err := d.Package.AddRelationship(d.mainPart, relationships+"/"+what, relative(d.mainPart, part))
		if err != nil {
			return nil, err
		}
		reference := b.el(what+"Reference", "type", value)
		reference.SetAttr("xmlns:r", relationships)
		reference.SetAttr("r:id", id)
		insertAfterAny(s.node, reference, []string{"headerReference", "footerReference"})
		d.Changed(d.mainPart)
	}

	// A different first page or different even pages also need a switch.
	switch kind {
	case lauda.FirstPage:
		s.property(b, "titlePg")
		d.Changed(d.mainPart)
	case lauda.EvenPages:
		if err := d.useEvenAndOddHeaders(); err != nil {
			return nil, err
		}
	}

	inside, root, err := d.builder(part)
	if err != nil {
		return nil, err
	}
	content := &container{builder: inside, parent: root, cell: true}
	// A single empty paragraph only exists because the part cannot be empty.
	var elements []*xmltree.Node
	for _, child := range root.Children() {
		if child.Kind() == xmltree.ElementKind {
			elements = append(elements, child)
		}
	}
	if len(elements) == 1 && word(elements[0]) == "p" && len(elements[0].Children()) == 0 {
		content.placeholder = elements[0]
	}
	return content, nil
}

// referenced returns the part the section itself points to, or "".
func (s *section) referenced(element, kind string) (string, error) {
	for _, child := range s.node.Children() {
		if word(child) != element {
			continue
		}
		var id, found string
		for _, a := range child.Attrs() {
			switch a.Name.Local {
			case "id":
				id = a.Value
			case "type":
				found = a.Value
			}
		}
		if found != kind {
			continue
		}
		rels, err := s.doc.Relationships(s.doc.mainPart)
		if err != nil {
			return "", err
		}
		for _, r := range rels {
			if r.ID == id {
				return resolve(s.doc.mainPart, r), nil
			}
		}
		return "", fmt.Errorf("%w: relationship %q", lauda.ErrPartNotFound, id)
	}
	return "", nil
}

// newPart adds a part beside the main one: name.xml for the kinds a document
// has only once, and name1.xml, name2.xml... for the others.
func (d *Document) newPart(name, contentType, content string) (string, error) {
	used := map[string]bool{}
	for _, existing := range d.Package.Names() {
		used[strings.ToLower(existing)] = true
	}
	folder := path.Dir(d.mainPart)
	part := ""
	if contentType == settingsType && !used[strings.ToLower(path.Join(folder, name+".xml"))] {
		part = path.Join(folder, name+".xml")
	}
	for n := 1; part == "" || used[strings.ToLower(part)]; n++ {
		part = path.Join(folder, fmt.Sprintf("%s%d.xml", name, n))
	}
	if err := d.Package.Set(part, []byte(content)); err != nil {
		return "", err
	}
	return part, d.Package.AddOverride(part, contentType)
}

// relative writes the target of a relationship from source to a part.
func relative(source, part string) string {
	if target, ok := strings.CutPrefix(part, path.Dir(source)+"/"); ok {
		return target
	}
	return "/" + part
}

// useEvenAndOddHeaders turns on, for the whole document, the difference between
// odd and even pages.
func (d *Document) useEvenAndOddHeaders() error {
	rels, err := d.Relationships(d.mainPart)
	if err != nil {
		return err
	}
	part := ""
	for _, r := range rels {
		if strings.HasSuffix(r.Type, "/settings") {
			part = resolve(d.mainPart, r)
		}
	}
	if part == "" {
		part, err = d.newPart("settings", settingsType, header+`<w:settings xmlns:w="`+transitional+`"></w:settings>`)
		if err != nil {
			return err
		}
		if _, err := d.Package.AddRelationship(d.mainPart, relationships+"/settings", relative(d.mainPart, part)); err != nil {
			return err
		}
	}
	b, root, err := d.builder(part)
	if err != nil {
		return err
	}
	if childNamed(root, "evenAndOddHeaders") == nil {
		insertAfterAny(root, b.el("evenAndOddHeaders"), beforeEvenAndOdd)
		d.Changed(part)
	}
	return nil
}
