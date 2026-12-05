// Package xmltree is an XML node tree that preserves the original document.
//
// Every node keeps the bytes it came from. While a node is not changed, it is
// written exactly as it was read: prefixes, quotes, entities, spaces and
// elements the library does not know. Only what changes is written again.
package xmltree

import (
	"maps"
	"strings"
)

// Kind tells what sort of thing a node is.
type Kind int

const (
	ElementKind   Kind = iota + 1 // <a>...</a>
	TextKind                      // text between elements (CDATA included)
	CommentKind                   // <!-- ... -->
	ProcInstKind                  // <?xml ... ?>
	DirectiveKind                 // <!DOCTYPE ...> before the root
)

// Name is the name as written in the file: "w:p" has Prefix "w" and Local "p".
type Name struct {
	Prefix string
	Local  string
}

// ParseName splits "prefix:local". Without a colon there is no prefix.
func ParseName(s string) Name {
	if prefix, local, found := strings.Cut(s, ":"); found {
		return Name{Prefix: prefix, Local: local}
	}
	return Name{Local: s}
}

// String joins the name back into the file format.
func (n Name) String() string {
	if n.Prefix == "" {
		return n.Local
	}
	return n.Prefix + ":" + n.Local
}

// Attr is an attribute, with entities already resolved (&amp; becomes &).
type Attr struct {
	Name  Name
	Value string
}

// Node is one node of the tree. Fields are private on purpose: every change
// goes through a method, which drops the original bytes of that node.
type Node struct {
	kind     Kind
	name     Name
	attrs    []Attr
	text     string
	parent   *Node
	children []*Node

	rawStart    []byte // original bytes of the opening tag (or the whole node, if not an element)
	rawEnd      []byte // original bytes of the closing tag
	selfClosing bool   // came as <a/>
}

// NewElement creates a new element, for example NewElement("w:p").
func NewElement(name string) *Node {
	return &Node{kind: ElementKind, name: ParseName(name)}
}

// NewText creates a text node.
func NewText(text string) *Node {
	return &Node{kind: TextKind, text: clean(text)}
}

// NewComment creates a comment. The text must not contain "--".
func NewComment(text string) *Node {
	return &Node{kind: CommentKind, rawStart: []byte("<!--" + text + "-->")}
}

// Kind, Name and Parent only read the node.
func (n *Node) Kind() Kind    { return n.kind }
func (n *Node) Name() Name    { return n.name }
func (n *Node) Parent() *Node { return n.parent }

// Is reports whether the node is an element with this name, as in Is("w:p").
func (n *Node) Is(name string) bool {
	return n.kind == ElementKind && n.name == ParseName(name)
}

// Children returns a copy of the child list, so that nodes can be removed
// while looping over the result.
func (n *Node) Children() []*Node {
	return append([]*Node(nil), n.children...)
}

// Attrs returns a copy of the attributes.
func (n *Node) Attrs() []Attr {
	return append([]Attr(nil), n.attrs...)
}

// Attr looks up an attribute by the name written in the file ("w:val").
func (n *Node) Attr(name string) (string, bool) {
	want := ParseName(name)
	for _, a := range n.attrs {
		if a.Name == want {
			return a.Value, true
		}
	}
	return "", false
}

// SetAttr changes an attribute value or appends the attribute at the end.
func (n *Node) SetAttr(name, value string) {
	want := ParseName(name)
	value = clean(value)
	n.touch()
	for i := range n.attrs {
		if n.attrs[i].Name == want {
			n.attrs[i].Value = value
			return
		}
	}
	n.attrs = append(n.attrs, Attr{Name: want, Value: value})
}

// RemoveAttr deletes an attribute, if it exists.
func (n *Node) RemoveAttr(name string) {
	want := ParseName(name)
	for i := range n.attrs {
		if n.attrs[i].Name == want {
			n.touch()
			n.attrs = append(n.attrs[:i:i], n.attrs[i+1:]...)
			return
		}
	}
}

// OnePrefix renames the attributes written with another prefix for the
// namespace of one of these prefixes, so that setting or removing an attribute
// by name reaches them. The addresses are those in scope at the node scope,
// which is the node itself or the one it was cloned from.
func (n *Node) OnePrefix(scope *Node, prefixes ...string) {
	for _, prefix := range prefixes {
		address := scope.bound(prefix)
		if address == "" {
			continue
		}
		for i, a := range n.attrs {
			if other := a.Name.Prefix; other != "" && other != "xmlns" && other != prefix && scope.bound(other) == address {
				n.touch()
				n.attrs[i].Name.Prefix = prefix
			}
		}
	}
}

// Canonical renames every element and attribute written with another prefix
// for one of these namespaces, so that finding, setting and removing by name
// reaches them. prefixes goes from address to the prefix wanted. Only what is
// renamed is written again.
func (n *Node) Canonical(prefixes map[string]string) {
	scope := map[string]string{}
	for node := n.parent; node != nil; node = node.parent {
		for _, a := range node.attrs {
			if _, inner := scope[a.Name.Local]; a.Name.Prefix == "xmlns" && !inner {
				scope[a.Name.Local] = a.Value
			}
		}
	}
	n.canonical(prefixes, scope)
}

func (n *Node) canonical(prefixes, scope map[string]string) {
	if n.kind != ElementKind {
		return
	}
	copied := false
	for _, a := range n.attrs {
		if a.Name.Prefix == "xmlns" {
			if !copied {
				scope, copied = maps.Clone(scope), true
			}
			scope[a.Name.Local] = a.Value
		}
	}
	// other is the prefix to use instead of this one, if any.
	other := func(prefix string) (string, bool) {
		want, known := prefixes[scope[prefix]]
		return want, known && want != prefix && scope[want] == scope[prefix]
	}
	if want, found := other(n.name.Prefix); found && n.name.Prefix != "" {
		n.name.Prefix = want
		n.rawStart, n.rawEnd, n.selfClosing = nil, nil, false
	}
	for i, a := range n.attrs {
		if a.Name.Prefix == "" || a.Name.Prefix == "xmlns" {
			continue
		}
		if want, found := other(a.Name.Prefix); found {
			n.touch()
			n.attrs[i].Name.Prefix = want
		}
	}
	for _, child := range n.children {
		child.canonical(prefixes, scope)
	}
}

// bound is the address a prefix stands for at the node.
func (n *Node) bound(prefix string) string {
	for node := n; node != nil; node = node.parent {
		for _, a := range node.attrs {
			if a.Name.Prefix == "xmlns" && a.Name.Local == prefix {
				return a.Value
			}
		}
	}
	return ""
}

// Text returns the text of the node. For an element, it joins the text of all
// descendants, in the order they appear.
func (n *Node) Text() string {
	if n.kind == TextKind || n.kind == CommentKind {
		return n.text
	}
	var b strings.Builder
	n.Walk(func(child *Node) bool {
		if child.kind == TextKind {
			b.WriteString(child.text)
		}
		return true
	})
	return b.String()
}

// SetText replaces the content: on a text node, the text itself; on an element,
// all children with a single text node.
func (n *Node) SetText(text string) {
	if n.kind == TextKind {
		n.text = clean(text)
		n.rawStart = nil
		return
	}
	if n.kind != ElementKind {
		return
	}
	for _, child := range n.children {
		child.parent = nil
	}
	n.children = nil
	if text != "" {
		n.Append(NewText(text))
	}
}

// Namespace finds the namespace address of the element, looking for the xmlns
// declaration on the node itself and then up through its parents.
func (n *Node) Namespace() string {
	for node := n; node != nil; node = node.parent {
		for _, a := range node.attrs {
			declaresPrefix := a.Name.Prefix == "xmlns" && a.Name.Local == n.name.Prefix
			declaresDefault := n.name.Prefix == "" && a.Name.Prefix == "" && a.Name.Local == "xmlns"
			if declaresPrefix || declaresDefault {
				return a.Value
			}
		}
	}
	return ""
}

// touch marks the opening tag of the element as changed.
func (n *Node) touch() {
	n.rawStart = nil
}
