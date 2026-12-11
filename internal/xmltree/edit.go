package xmltree

import "slices"

// This file has the operations that change the tree: insert, replace, remove,
// copy and search. The rest of the library is written on top of them.

// Append puts the nodes after the last child. A node that already lives somewhere
// else is taken out of there first, like dragging a file.
func (n *Node) Append(nodes ...*Node) {
	for _, node := range nodes {
		n.insertAt(len(n.children), node)
	}
}

// Prepend puts a node as the first child.
func (n *Node) Prepend(node *Node) {
	n.insertAt(0, node)
}

// InsertBefore puts node as the sibling right before n.
// It does nothing if n has no parent.
func (n *Node) InsertBefore(node *Node) {
	if n.parent == nil || node == n {
		return
	}
	node.Remove()
	n.parent.insertAt(n.index(), node)
}

// InsertAfter puts node as the sibling right after n.
func (n *Node) InsertAfter(node *Node) {
	if n.parent == nil || node == n {
		return
	}
	node.Remove()
	n.parent.insertAt(n.index()+1, node)
}

// ReplaceWith puts the nodes where n is and takes n out of the tree.
func (n *Node) ReplaceWith(nodes ...*Node) {
	if n.parent == nil {
		return
	}
	last := n
	for _, node := range nodes {
		if node == n {
			continue
		}
		last.InsertAfter(node)
		last = node
	}
	n.Remove()
}

// Rename changes the name of an element, keeping attributes and children.
func (n *Node) Rename(name string) {
	if n.kind != ElementKind {
		return
	}
	n.name = ParseName(name)
	n.rawStart, n.rawEnd, n.selfClosing = nil, nil, false
	n.changed()
}

// Remove takes the node out of its parent. Its children go with it.
func (n *Node) Remove() {
	if n.parent == nil {
		return
	}
	i := n.index()
	n.parent.own()
	n.parent.children = slices.Delete(n.parent.children, i, i+1)
	n.parent.stamp++
	n.parent = nil
}

// Clone makes a full, detached copy (no parent). The original bytes are shared,
// because they are never modified in place.
func (n *Node) Clone() *Node {
	copied := *n
	copied.parent, copied.lent, copied.found = nil, false, nil
	copied.attrs = append([]Attr(nil), n.attrs...)
	copied.children = make([]*Node, len(n.children))
	for i, child := range n.children {
		c := child.Clone()
		c.parent = &copied
		copied.children[i] = c
	}
	return &copied
}

// Walk visits the node and its descendants in order. If the function returns
// false, the children of that node are skipped.
func (n *Node) Walk(visit func(*Node) bool) {
	if !visit(n) {
		return
	}
	for _, child := range n.children {
		child.Walk(visit)
	}
}

// Find returns the first descendant (or the node itself) with the given name.
func (n *Node) Find(name string) *Node {
	if all := n.FindAll(name); len(all) > 0 {
		return all[0]
	}
	return nil
}

// FindAll returns every element with the given name, in document order.
func (n *Node) FindAll(name string) []*Node {
	want := ParseName(name)
	var found []*Node
	n.Walk(func(node *Node) bool {
		if node.kind == ElementKind && node.name == want {
			found = append(found, node)
		}
		return true
	})
	return found
}

// index is the position of n among its siblings. The search starts where the
// node was the last time and goes outwards, since it rarely moves far: a table
// of thousands of rows would otherwise be read from the start for each row.
func (n *Node) index() int {
	siblings := n.parent.children
	start := max(min(n.at, len(siblings)-1), 0)
	for before, after := start, start+1; before >= 0 || after < len(siblings); before, after = before-1, after+1 {
		if before >= 0 && siblings[before] == n {
			n.at = before
			return before
		}
		if after < len(siblings) && siblings[after] == n {
			n.at = after
			return after
		}
	}
	return -1
}

// Index is the position of the node among the children of its parent, or -1
// if it has no parent.
func (n *Node) Index() int {
	if n.parent == nil {
		return -1
	}
	return n.index()
}

// insertAt is the only place that adds children.
func (n *Node) insertAt(i int, node *Node) {
	// Only elements have children, and a node cannot be put inside itself.
	if n.kind != ElementKind || node == nil {
		return
	}
	for ancestor := n; ancestor != nil; ancestor = ancestor.parent {
		if ancestor == node {
			return
		}
	}
	// Taking it out first may shift the position, if both are siblings.
	if node.parent == n && node.index() < i {
		i--
	}
	node.Remove()
	n.own()
	node.parent, node.at = n, i
	n.children = slices.Insert(n.children, i, node)
	n.stamp++
}
