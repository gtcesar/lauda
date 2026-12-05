package pack

import (
	"fmt"
	"path"
	"strconv"
	"strings"

	"github.com/gtcesar/lauda/internal/xmltree"
)

// This file handles the .docx index (Open Packaging Conventions): content types
// and the relationships between parts.

// ContentTypesName is the file that declares the type of every part.
const ContentTypesName = "[Content_Types].xml"

// Relationship is a link from one part to another (or to the outside, as in a hyperlink).
type Relationship struct {
	ID       string
	Type     string
	Target   string
	External bool
}

// parseXML reads a part as a tree, naming the part if it fails.
func (p *Package) parseXML(name string) (*xmltree.Node, error) {
	data, err := p.Read(name)
	if err != nil {
		return nil, err
	}
	doc, err := xmltree.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return doc.Root(), nil
}

// children returns the child elements with a local name, whatever the prefix.
func children(node *xmltree.Node, local string) []*xmltree.Node {
	var found []*xmltree.Node
	for _, child := range node.Children() {
		if child.Kind() == xmltree.ElementKind && child.Name().Local == local {
			found = append(found, child)
		}
	}
	return found
}

// ContentType tells the type of a part. A declaration by name (Override)
// wins over one by extension (Default).
func (p *Package) ContentType(name string) (string, error) {
	root, err := p.parseXML(ContentTypesName)
	if err != nil {
		return "", err
	}
	for _, override := range children(root, "Override") {
		part, _ := override.Attr("PartName")
		if strings.EqualFold(strings.TrimPrefix(part, "/"), name) {
			contentType, _ := override.Attr("ContentType")
			return contentType, nil
		}
	}
	extension := strings.TrimPrefix(path.Ext(name), ".")
	for _, def := range children(root, "Default") {
		if ext, _ := def.Attr("Extension"); strings.EqualFold(ext, extension) {
			contentType, _ := def.Attr("ContentType")
			return contentType, nil
		}
	}
	return "", nil
}

// relationshipsName: the links of "word/document.xml" live in
// "word/_rels/document.xml.rels"; the package links, in "_rels/.rels".
func relationshipsName(source string) string {
	dir, file := path.Split(source)
	return dir + "_rels/" + file + ".rels"
}

// Relationships lists the links of a part. With an empty source, the package links.
// A part without a .rels file simply has no links.
func (p *Package) Relationships(source string) ([]Relationship, error) {
	name := relationshipsName(source)
	if !p.Has(name) {
		return nil, nil
	}
	root, err := p.parseXML(name)
	if err != nil {
		return nil, err
	}
	var rels []Relationship
	for _, node := range children(root, "Relationship") {
		var r Relationship
		r.ID, _ = node.Attr("Id")
		r.Type, _ = node.Attr("Type")
		r.Target, _ = node.Attr("Target")
		mode, _ := node.Attr("TargetMode")
		r.External = mode == "External"
		rels = append(rels, r)
	}
	return rels, nil
}

// ResolveTarget turns the target of a relationship into a part name.
// It returns empty for an external target or one that would leave the package.
func ResolveTarget(source string, r Relationship) string {
	if r.External {
		return ""
	}
	target := r.Target
	if !strings.HasPrefix(target, "/") {
		target = path.Join(path.Dir(source), target)
	}
	target = strings.TrimPrefix(path.Clean(target), "/")
	if !safeName(target) {
		return ""
	}
	return target
}

const relationshipsNamespace = "http://schemas.openxmlformats.org/package/2006/relationships"

// edit parses a part, lets change modify the tree and writes it back.
func (p *Package) edit(name string, change func(root *xmltree.Node)) error {
	data, err := p.Read(name)
	if err != nil {
		return err
	}
	doc, err := xmltree.Parse(data)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	change(doc.Root())
	return p.Set(name, doc.Bytes())
}

// sibling creates a child element with the same prefix as its parent.
func sibling(parent *xmltree.Node, local string) *xmltree.Node {
	name := xmltree.Name{Prefix: parent.Name().Prefix, Local: local}
	node := xmltree.NewElement(name.String())
	parent.Append(node)
	return node
}

// AddRelationship links source to a target inside the package and returns the
// id of the link. A link that already exists is reused.
func (p *Package) AddRelationship(source, kind, target string) (string, error) {
	return p.relate(source, kind, target, false)
}

// AddExternalRelationship links source to an address outside the package.
func (p *Package) AddExternalRelationship(source, kind, address string) (string, error) {
	return p.relate(source, kind, address, true)
}

func (p *Package) relate(source, kind, target string, external bool) (string, error) {
	existing, err := p.Relationships(source)
	if err != nil {
		return "", err
	}
	used := map[string]bool{}
	for _, r := range existing {
		if r.Type == kind && r.Target == target && r.External == external {
			return r.ID, nil
		}
		used[r.ID] = true
	}
	number := 1
	for used["rId"+strconv.Itoa(number)] {
		number++
	}
	id := "rId" + strconv.Itoa(number)

	name := relationshipsName(source)
	if !p.Has(name) {
		empty := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n" +
			`<Relationships xmlns="` + relationshipsNamespace + `"></Relationships>`
		if err := p.Set(name, []byte(empty)); err != nil {
			return "", err
		}
	}
	return id, p.edit(name, func(root *xmltree.Node) {
		node := sibling(root, "Relationship")
		node.SetAttr("Id", id)
		node.SetAttr("Type", kind)
		node.SetAttr("Target", target)
		if external {
			node.SetAttr("TargetMode", "External")
		}
	})
}

// AddDefaultType declares the type of an extension, if it is not declared yet.
func (p *Package) AddDefaultType(extension, contentType string) error {
	root, err := p.parseXML(ContentTypesName)
	if err != nil {
		return err
	}
	for _, def := range children(root, "Default") {
		if ext, _ := def.Attr("Extension"); strings.EqualFold(ext, extension) {
			return nil
		}
	}
	return p.edit(ContentTypesName, func(root *xmltree.Node) {
		node := sibling(root, "Default")
		node.SetAttr("Extension", extension)
		node.SetAttr("ContentType", contentType)
	})
}

// AddOverride declares the type of one part by its name.
func (p *Package) AddOverride(name, contentType string) error {
	return p.edit(ContentTypesName, func(root *xmltree.Node) {
		node := sibling(root, "Override")
		node.SetAttr("PartName", "/"+name)
		node.SetAttr("ContentType", contentType)
	})
}
