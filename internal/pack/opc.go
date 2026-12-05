package pack

import (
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
	root, err := p.tree(ContentTypesName)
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

// links is what is known of one relationships file.
type links struct {
	list []Relationship
	ids  map[Relationship]string // id of each link, by everything but the id
	used map[string]bool
	next int // no number below it is free
}

func (l *links) add(r Relationship) {
	l.list = append(l.list, r)
	l.used[r.ID] = true
	key := r
	key.ID = ""
	if _, ok := l.ids[key]; !ok {
		l.ids[key] = r.ID
	}
}

// links reads the relationships of a part once; nil if it has none.
func (p *Package) links(source string) (*links, error) {
	name := relationshipsName(source)
	e := p.find(name)
	if e == nil {
		return nil, nil
	}
	if e.links != nil {
		return e.links, nil
	}
	root, err := p.tree(name)
	if err != nil {
		return nil, err
	}
	l := &links{ids: map[Relationship]string{}, used: map[string]bool{}, next: 1}
	for _, node := range children(root, "Relationship") {
		var r Relationship
		r.ID, _ = node.Attr("Id")
		r.Type, _ = node.Attr("Type")
		r.Target, _ = node.Attr("Target")
		mode, _ := node.Attr("TargetMode")
		r.External = mode == "External"
		l.add(r)
	}
	e.links = l
	return l, nil
}

// Relationships lists the links of a part. With an empty source, the package
// links. A part without a .rels file simply has no links. The list is shared:
// copy it before changing it.
func (p *Package) Relationships(source string) ([]Relationship, error) {
	l, err := p.links(source)
	if l == nil {
		return nil, err
	}
	return l.list[:len(l.list):len(l.list)], nil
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
	name := relationshipsName(source)
	if !p.Has(name) {
		empty := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n" +
			`<Relationships xmlns="` + relationshipsNamespace + `"></Relationships>`
		if err := p.Set(name, []byte(empty)); err != nil {
			return "", err
		}
	}
	l, err := p.links(source)
	if err != nil {
		return "", err
	}
	r := Relationship{Type: kind, Target: target, External: external}
	if id, ok := l.ids[r]; ok {
		return id, nil
	}
	for l.used["rId"+strconv.Itoa(l.next)] {
		l.next++
	}
	r.ID = "rId" + strconv.Itoa(l.next)
	err = p.edit(name, func(root *xmltree.Node) {
		node := sibling(root, "Relationship")
		node.SetAttr("Id", r.ID)
		node.SetAttr("Type", kind)
		node.SetAttr("Target", target)
		if external {
			node.SetAttr("TargetMode", "External")
		}
	})
	if err != nil {
		return "", err
	}
	l.add(r)
	return r.ID, nil
}

// AddDefaultType declares the type of an extension, if it is not declared yet.
func (p *Package) AddDefaultType(extension, contentType string) error {
	root, err := p.tree(ContentTypesName)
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

// AddOverride declares the type of one part by its name, replacing what was
// declared for it.
func (p *Package) AddOverride(name, contentType string) error {
	return p.edit(ContentTypesName, func(root *xmltree.Node) {
		var node *xmltree.Node
		for _, declared := range children(root, "Override") {
			if part, _ := declared.Attr("PartName"); strings.EqualFold(part, "/"+name) {
				node = declared
				break
			}
		}
		if node == nil {
			node = sibling(root, "Override")
		}
		node.SetAttr("PartName", "/"+name)
		node.SetAttr("ContentType", contentType)
	})
}
