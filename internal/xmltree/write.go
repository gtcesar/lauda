package xmltree

import (
	"bytes"
	"strings"
	"unicode/utf8"
)

// Bytes writes the document. Whatever was not changed comes out as it was read.
func (d *Document) Bytes() []byte {
	var b bytes.Buffer
	b.Write(d.bom)
	for _, node := range d.before {
		node.write(&b)
	}
	d.root.write(&b)
	for _, node := range d.after {
		node.write(&b)
	}
	return b.Bytes()
}

// Bytes writes only this node and its children.
func (n *Node) Bytes() []byte {
	var b bytes.Buffer
	n.write(&b)
	return b.Bytes()
}

func (n *Node) write(b *bytes.Buffer) {
	if n.kind != ElementKind {
		switch {
		case n.rawStart != nil:
			b.Write(n.rawStart)
		case n.kind == TextKind:
			textEscaper.WriteString(b, n.text)
		}
		return
	}

	// A <a/> that still has no children and no change is written as it came.
	if n.selfClosing && len(n.children) == 0 && n.rawStart != nil {
		b.Write(n.rawStart)
		return
	}

	// The original opening tag is only usable if it does not end in "/>".
	if n.rawStart != nil && !n.selfClosing {
		b.Write(n.rawStart)
	} else {
		b.WriteByte('<')
		b.WriteString(n.name.String())
		for _, a := range n.attrs {
			b.WriteByte(' ')
			b.WriteString(a.Name.String())
			b.WriteString(`="`)
			attrEscaper.WriteString(b, a.Value)
			b.WriteByte('"')
		}
		if len(n.children) == 0 {
			b.WriteString("/>")
			return
		}
		b.WriteByte('>')
	}

	for _, child := range n.children {
		child.write(b)
	}

	if len(n.rawEnd) > 0 {
		b.Write(n.rawEnd)
		return
	}
	b.WriteString("</" + n.name.String() + ">")
}

var (
	textEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\r", "&#xD;")
	// In attributes, line breaks and tabs become character references so that
	// a reader does not turn them into plain spaces.
	attrEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;",
		"\t", "&#x9;", "\n", "&#xA;", "\r", "&#xD;")
)

// clean replaces characters XML 1.0 forbids (such as the zero byte) with U+FFFD,
// so a user value never produces a file that cannot be opened.
func clean(s string) string {
	valid := func(r rune) bool {
		return r == '\t' || r == '\n' || r == '\r' ||
			(r >= 0x20 && r <= 0xD7FF) || (r >= 0xE000 && r <= 0xFFFD) || r >= 0x10000
	}
	if utf8.ValidString(s) && strings.IndexFunc(s, func(r rune) bool { return !valid(r) }) < 0 {
		return s
	}
	return strings.Map(func(r rune) rune {
		if valid(r) {
			return r
		}
		return utf8.RuneError
	}, s)
}
