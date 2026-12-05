package docx

// The properties of a .docx live in docProps/core.xml, linked from the package.

import (
	"fmt"
	"strings"
	"time"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/document"
	"github.com/gtcesar/lauda/internal/xmltree"
)

const (
	coreNamespace    = "http://schemas.openxmlformats.org/package/2006/metadata/core-properties"
	coreRelationship = "http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties"
	coreType         = "application/vnd.openxmlformats-package.core-properties+xml"
	termsNamespace   = "http://purl.org/dc/terms/"
	schemaInstance   = "http://www.w3.org/2001/XMLSchema-instance"
)

var (
	titleName       = document.Name{URI: document.DublinCore, Prefix: "dc", Local: "title"}
	subjectName     = document.Name{URI: document.DublinCore, Prefix: "dc", Local: "subject"}
	authorName      = document.Name{URI: document.DublinCore, Prefix: "dc", Local: "creator"}
	descriptionName = document.Name{URI: document.DublinCore, Prefix: "dc", Local: "description"}
	keywordsName    = document.Name{URI: coreNamespace, Prefix: "cp", Local: "keywords"}
	createdName     = document.Name{URI: termsNamespace, Prefix: "dcterms", Local: "created"}
	modifiedName    = document.Name{URI: termsNamespace, Prefix: "dcterms", Local: "modified"}
)

// corePart returns the part of the properties, or "" if there is none.
func (d *Document) corePart() (string, error) {
	rels, err := d.core.Package.Relationships("")
	if err != nil {
		return "", err
	}
	for _, r := range rels {
		if strings.HasSuffix(r.Type, "/core-properties") && !r.External {
			name := d.core.Package.Name(strings.TrimPrefix(r.Target, "/"))
			if d.core.Package.Has(name) {
				return name, nil
			}
		}
	}
	return "", nil
}

// Properties reads the description of the document.
func (d *Document) Properties() (lauda.Properties, error) {
	var found lauda.Properties
	part, err := d.corePart()
	if err != nil || part == "" {
		return found, err
	}
	tree, err := d.core.Tree(part)
	if err != nil {
		return found, err
	}
	root := tree.Root()
	found.Title = document.Value(root, titleName)
	found.Subject = document.Value(root, subjectName)
	found.Author = document.Value(root, authorName)
	found.Description = document.Value(root, descriptionName)
	found.Keywords = document.Value(root, keywordsName)
	found.Created = document.Date(document.Value(root, createdName))
	found.Modified = document.Date(document.Value(root, modifiedName))
	return found, nil
}

// SetProperties writes the fields that are filled and keeps the others.
func (d *Document) SetProperties(properties lauda.Properties) error {
	if document.NothingToWrite(properties) {
		return nil
	}
	if len(document.Keywords(properties.Keywords)) == 0 {
		properties.Keywords = "" // keeps the ones there
	}
	part, err := d.corePart()
	if err != nil {
		return err
	}
	if part == "" {
		part = "docProps/core.xml"
		if d.core.Package.Taken(part) {
			return fmt.Errorf("%w: %s is not the properties of the document", lauda.ErrUnsupported, part)
		}
		empty := header + `<cp:coreProperties xmlns:cp="` + coreNamespace + `"></cp:coreProperties>`
		if err := d.core.Package.Set(part, []byte(empty)); err != nil {
			return err
		}
		if err := d.core.Package.AddOverride(part, coreType); err != nil {
			return err
		}
		if _, err := d.core.Package.AddRelationship("", coreRelationship, part); err != nil {
			return err
		}
	}
	tree, err := d.core.Tree(part)
	if err != nil {
		return err
	}
	root := tree.Root()
	set := func(name document.Name, value string) *xmltree.Node {
		if value == "" {
			return nil
		}
		d.core.Changed(part)
		return document.SetElements(root, root, name, value)[0]
	}
	set(titleName, properties.Title)
	set(subjectName, properties.Subject)
	set(authorName, properties.Author)
	set(descriptionName, properties.Description)
	set(keywordsName, properties.Keywords)
	// The dates say which kind of date they hold.
	for _, date := range []struct {
		name  document.Name
		value string
	}{{createdName, dateOf(properties.Created)}, {modifiedName, dateOf(properties.Modified)}} {
		if node := set(date.name, date.value); node != nil {
			instance := document.Prefix(root, schemaInstance, "xsi")
			node.SetAttr(instance+":type", node.Name().Prefix+":W3CDTF")
		}
	}
	return nil
}

// dateOf is empty for a date that was not given.
func dateOf(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return document.DateTime(t)
}
