package pack

import "github.com/gtcesar/lauda/internal/xmltree"

// This file handles the .odt index: the manifest in META-INF.

// ManifestName is the file list OpenDocument requires.
const ManifestName = "META-INF/manifest.xml"

// ManifestEntry is one line of the manifest.
type ManifestEntry struct {
	Path      string
	MediaType string
	Encrypted bool
}

// Manifest reads the declared file list.
func (p *Package) Manifest() ([]ManifestEntry, error) {
	root, err := p.tree(ManifestName)
	if err != nil {
		return nil, err
	}
	var entries []ManifestEntry
	for _, node := range children(root, "file-entry") {
		var e ManifestEntry
		// The prefix is usually "manifest", but the file decides.
		for _, attr := range node.Attrs() {
			switch attr.Name.Local {
			case "full-path":
				e.Path = attr.Value
			case "media-type":
				e.MediaType = attr.Value
			}
		}
		e.Encrypted = len(children(node, "encryption-data")) > 0
		entries = append(entries, e)
	}
	return entries, nil
}

// AddManifestEntry declares a file of the package, if it is not declared yet.
func (p *Package) AddManifestEntry(name, mediaType string) error {
	var listed map[string]bool
	if e := p.find(ManifestName); e != nil {
		listed = e.listed
	}
	if listed == nil {
		entries, err := p.Manifest()
		if err != nil {
			return err
		}
		listed = map[string]bool{}
		for _, e := range entries {
			listed[e.Path] = true
		}
		p.find(ManifestName).listed = listed
	}
	if listed[name] {
		return nil
	}
	listed[name] = true
	return p.edit(ManifestName, func(root *xmltree.Node) {
		node := sibling(root, "file-entry")
		prefix := root.Name().Prefix + ":"
		node.SetAttr(prefix+"full-path", name)
		node.SetAttr(prefix+"media-type", mediaType)
	})
}
