package document

// The properties of a document are a small XML part in both formats, with the
// same Dublin Core names for most of them.

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/xmltree"
)

// Name is an element of a properties part.
type Name struct{ URI, Prefix, Local string }

// DublinCore is the namespace both formats share.
const DublinCore = "http://purl.org/dc/elements/1.1/"

// DateTime is how a date of the properties is written, in UTC.
func DateTime(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05Z") }

// Elements lists the children of parent with that name.
func Elements(parent *xmltree.Node, name Name) []*xmltree.Node {
	if parent == nil {
		return nil
	}
	var found []*xmltree.Node
	for _, child := range parent.Children() {
		if child.Kind() == xmltree.ElementKind && child.Name().Local == name.Local && child.Namespace() == name.URI {
			found = append(found, child)
		}
	}
	return found
}

// Value is the text of the first element with that name, or "".
func Value(parent *xmltree.Node, name Name) string {
	if found := Elements(parent, name); len(found) > 0 {
		return found[0].Text()
	}
	return ""
}

// Prefix returns how the document writes a namespace, declaring it on the root
// if it does not yet.
func Prefix(root *xmltree.Node, uri, wanted string) string {
	for _, a := range root.Attrs() {
		if a.Name.Prefix == "xmlns" && a.Value == uri {
			return a.Name.Local
		}
	}
	prefix := wanted
	for n := 1; ; n++ {
		if _, taken := root.Attr("xmlns:" + prefix); !taken {
			break
		}
		prefix = wanted + strconv.Itoa(n)
	}
	root.SetAttr("xmlns:"+prefix, uri)
	return prefix
}

// SetElements makes parent hold one element of that name for each value, in the
// place of the ones it had. It returns them.
func SetElements(root, parent *xmltree.Node, name Name, values ...string) []*xmltree.Node {
	old := Elements(parent, name)
	prefix := Prefix(root, name.URI, name.Prefix)
	var added []*xmltree.Node
	for _, value := range values {
		node := xmltree.NewElement(prefix + ":" + name.Local)
		node.Append(xmltree.NewText(value))
		if len(old) > 0 {
			old[0].InsertBefore(node)
		} else {
			parent.Append(node)
		}
		added = append(added, node)
	}
	for _, node := range old {
		node.Remove()
	}
	return added
}

// NothingToWrite reports properties with no field filled. Keywords made only of
// commas have no word.
func NothingToWrite(p lauda.Properties) bool {
	return p.Title == "" && p.Subject == "" && p.Author == "" && p.Description == "" &&
		len(Keywords(p.Keywords)) == 0 && p.Created.IsZero() && p.Modified.IsZero()
}

// Keywords splits a list written with commas.
func Keywords(list string) []string {
	words := strings.Split(list, ",")
	for i := range words {
		words[i] = strings.TrimSpace(words[i])
	}
	return slices.DeleteFunc(words, func(word string) bool { return word == "" })
}
