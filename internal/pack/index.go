package pack

import (
	"fmt"

	"github.com/gtcesar/lauda/internal/xmltree"
)

// The index files (relationships, content types, manifest) change with almost
// every link or picture added. Reading and writing them whole each time would
// cost the square of their size, so their tree stays in memory and is only
// written back when the content of the file is wanted.

// tree returns the parsed form of an index file. The caller only reads it: edit
// is the way to change it.
func (p *Package) tree(name string) (*xmltree.Node, error) {
	e := p.find(name)
	if e != nil && e.tree != nil {
		return e.tree.Root(), nil
	}
	data, err := p.Read(name) // reports a missing part
	if err != nil {
		return nil, err
	}
	doc, err := xmltree.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	e = p.find(name)
	e.tree = doc
	return doc.Root(), nil
}

// edit lets change modify the tree of an index file.
func (p *Package) edit(name string, change func(root *xmltree.Node)) error {
	root, err := p.tree(name)
	if err != nil {
		return err
	}
	change(root)
	p.find(name).edited = true
	return nil
}

// sync writes into the content what was changed in the tree.
func (e *entry) sync() {
	if e.edited {
		e.source, e.content, e.edited = nil, e.tree.Bytes(), false
	}
}

// forget drops what was derived from a content that is being replaced.
func (e *entry) forget() {
	e.tree, e.edited, e.links, e.listed = nil, false, nil, nil
}

// sibling creates a child element with the same prefix as its parent.
func sibling(parent *xmltree.Node, local string) *xmltree.Node {
	name := xmltree.Name{Prefix: parent.Name().Prefix, Local: local}
	node := xmltree.NewElement(name.String())
	parent.Append(node)
	return node
}
