package pack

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
	root, err := p.parseXML(ManifestName)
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
