// Package xmltree is an XML node tree that preserves the original document.
//
// Every node keeps the bytes it came from. While a node is not changed, it is
// written exactly as it was read: prefixes, quotes, entities, spaces and
// elements the library does not know. Only what changes is written again.
package xmltree

import (
	"iter"
	"maps"
	"slices"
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

	lent bool // Children gave the child list away: copy it before changing it
	at   int  // where the node was among its siblings the last time it was looked for

	// stamp changes whenever the list of children, or the name or the attributes
	// of one of them, changes: what ChildWith keeps is only good for one stamp.
	stamp uint64
	found *childIndex
}

// childIndex is what ChildWith remembers of a node with many children.
type childIndex struct {
	stamp     uint64
	attribute Name
	first     map[childKey]*Node
}

type childKey struct {
	element Name
	value   string
}

// Below this, looking at each child is as fast as remembering them.
const indexFrom = 32

// ChildWith returns the first child element with this name whose attribute has
// this value, or nil. A node with many children, such as the list of styles of
// a long document, is read once and remembered until something in it changes.
func (n *Node) ChildWith(element, attribute, value string) *Node {
	key := childKey{ParseName(element), value}
	want := ParseName(attribute)
	if len(n.children) < indexFrom {
		for _, child := range n.children {
			if child.kind == ElementKind && child.name == key.element {
				if got, ok := child.attr(want); ok && got == value {
					return child
				}
			}
		}
		return nil
	}
	if n.found == nil || n.found.stamp != n.stamp || n.found.attribute != want {
		first := make(map[childKey]*Node, len(n.children))
		for _, child := range n.children {
			if child.kind != ElementKind {
				continue
			}
			if got, ok := child.attr(want); ok {
				if at := (childKey{child.name, got}); first[at] == nil {
					first[at] = child
				}
			}
		}
		n.found = &childIndex{stamp: n.stamp, attribute: want, first: first}
	}
	return n.found.first[key]
}

// Stamp is a number that changes whenever a child comes or goes, or the name or
// an attribute of one changes. What was worked out from them is good while the
// stamp is the same.
func (n *Node) Stamp() uint64 { return n.stamp }

// changed tells the parent that the name or the attributes of this child are
// not what they were.
func (n *Node) changed() {
	if n.parent != nil {
		n.parent.stamp++
	}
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

// Children returns the child list as it is now, so that nodes can be removed
// while looping over the result. The list must not be changed: it is the one
// of the node until the node changes, which then makes a copy for itself.
func (n *Node) Children() []*Node {
	if len(n.children) == 0 {
		return nil
	}
	n.lent = true
	return n.children[:len(n.children):len(n.children)]
}

// Each goes through the children without copying the list, for loops that only
// look: nothing may be added to the node or taken from it before the loop ends.
func (n *Node) Each() iter.Seq[*Node] {
	return func(yield func(*Node) bool) {
		for _, child := range n.children {
			if !yield(child) {
				return
			}
		}
	}
}

// Backward is Each from the last child to the first.
func (n *Node) Backward() iter.Seq[*Node] {
	return func(yield func(*Node) bool) {
		for i := len(n.children) - 1; i >= 0; i-- {
			if !yield(n.children[i]) {
				return
			}
		}
	}
}

// ChildrenBetween returns a copy of the children from one position up to, and
// not including, another; nil if there is none.
func (n *Node) ChildrenBetween(from, to int) []*Node {
	from, to = max(from, 0), min(to, len(n.children))
	if from >= to {
		return nil
	}
	return slices.Clone(n.children[from:to])
}

// own makes the child list safe to change: a list given away by Children stays
// with whoever got it.
func (n *Node) own() {
	if n.lent {
		n.children, n.lent = slices.Clone(n.children), false
	}
}

// Attrs returns a copy of the attributes.
func (n *Node) Attrs() []Attr {
	return append([]Attr(nil), n.attrs...)
}

// Attr looks up an attribute by the name written in the file ("w:val").
func (n *Node) Attr(name string) (string, bool) {
	return n.attr(ParseName(name))
}

func (n *Node) attr(want Name) (string, bool) {
	for _, a := range n.attrs {
		if a.Name == want {
			return a.Value, true
		}
	}
	return "", false
}

// AttrLocal looks up an attribute by its name without the prefix, whatever the
// prefix is; a namespace declaration is not one.
func (n *Node) AttrLocal(local string) (string, bool) {
	for _, a := range n.attrs {
		if a.Name.Local == local && a.Name.Prefix != "xmlns" {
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
		n.changed()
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
	n.children, n.lent = nil, false
	n.stamp++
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
	n.changed()
}
