package odt

// The properties of an .odt live in meta.xml.

import (
	"fmt"
	"strings"
	"time"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/document"
	"github.com/gtcesar/lauda/internal/xmltree"
)

const (
	metaPart      = "meta.xml"
	metaNamespace = "urn:oasis:names:tc:opendocument:xmlns:meta:1.0"
)

var (
	titleName       = document.Name{URI: document.DublinCore, Prefix: "dc", Local: "title"}
	subjectName     = document.Name{URI: document.DublinCore, Prefix: "dc", Local: "subject"}
	descriptionName = document.Name{URI: document.DublinCore, Prefix: "dc", Local: "description"}
	lastAuthorName  = document.Name{URI: document.DublinCore, Prefix: "dc", Local: "creator"}
	modifiedName    = document.Name{URI: document.DublinCore, Prefix: "dc", Local: "date"}
	authorName      = document.Name{URI: metaNamespace, Prefix: "meta", Local: "initial-creator"}
	keywordName     = document.Name{URI: metaNamespace, Prefix: "meta", Local: "keyword"}
	createdName     = document.Name{URI: metaNamespace, Prefix: "meta", Local: "creation-date"}
)

// meta returns the element that holds the properties, or nil.
func meta(root *xmltree.Node) *xmltree.Node {
	for _, child := range root.Children() {
		if officeElement(child) == "meta" {
			return child
		}
	}
	return nil
}

// Properties reads the description of the document.
func (d *Document) Properties() (lauda.Properties, error) {
	var found lauda.Properties
	if !d.core.Package.Has(metaPart) {
		return found, nil
	}
	tree, err := d.core.Tree(metaPart)
	if err != nil {
		return found, err
	}
	holder := meta(tree.Root())
	found.Title = document.Value(holder, titleName)
	found.Subject = document.Value(holder, subjectName)
	found.Description = document.Value(holder, descriptionName)
	// Who made it; dc:creator is who changed it last.
	if found.Author = document.Value(holder, authorName); found.Author == "" {
		found.Author = document.Value(holder, lastAuthorName)
	}
	var words []string
	for _, node := range document.Elements(holder, keywordName) {
		words = append(words, node.Text())
	}
	found.Keywords = strings.Join(words, ", ")
	found.Created = document.Date(document.Value(holder, createdName))
	found.Modified = document.Date(document.Value(holder, modifiedName))
	return found, nil
}

// SetProperties writes the fields that are filled and keeps the others.
func (d *Document) SetProperties(properties lauda.Properties) error {
	if document.NothingToWrite(properties) {
		return nil
	}
	office := namespaces[0].uri
	if !d.core.Package.Has(metaPart) {
		empty := `<?xml version="1.0" encoding="UTF-8"?>` + "\n" +
			`<office:document-meta xmlns:office="` + office + `" office:version="1.4"><office:meta></office:meta></office:document-meta>`
		if err := d.core.Package.Set(metaPart, []byte(empty)); err != nil {
			return err
		}
		if err := d.core.Package.AddManifestEntry(metaPart, "text/xml"); err != nil {
			return err
		}
	}
	tree, err := d.core.Tree(metaPart)
	if err != nil {
		return err
	}
	root := tree.Root()
	holder := meta(root)
	if holder == nil {
		if root.Namespace() != office {
			return fmt.Errorf("%w: %s", lauda.ErrWrongFormat, metaPart)
		}
		holder = xmltree.NewElement(root.Name().Prefix + ":meta")
		root.Append(holder)
	}
	set := func(name document.Name, values ...string) {
		if len(values) == 0 || len(values) == 1 && values[0] == "" {
			return
		}
		document.SetElements(root, holder, name, values...)
		d.core.Changed(metaPart)
	}
	set(titleName, properties.Title)
	set(subjectName, properties.Subject)
	set(descriptionName, properties.Description)
	set(authorName, properties.Author)
	set(keywordName, document.Keywords(properties.Keywords)...)
	set(createdName, dateOf(properties.Created))
	set(modifiedName, dateOf(properties.Modified))
	return nil
}

// dateOf is empty for a date that was not given.
func dateOf(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return document.DateTime(t)
}
