package xmltree

import (
	"bytes"
	"errors"
	"strconv"
	"strings"
	"testing"
)

// An XML with everything that tends to get lost: BOM, declaration, prefixes,
// single quotes, entities, CDATA, comment, spaces and unknown elements.
const tricky = "\xEF\xBB\xBF<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"yes\"?>\r\n" +
	`<w:doc xmlns:w="urn:w" xmlns:x='urn:x'><!-- note -->
  <w:p x:a='1 &amp; 2'  w:b="&#233;"><w:t xml:space="preserve">  café &lt;world&gt;  </w:t></w:p>
  <x:unknown><![CDATA[a<b]]></x:unknown><w:vazio /><w:even></w:even>
</w:doc>
`

func parse(t *testing.T, s string) *Document {
	t.Helper()
	doc, err := Parse([]byte(s))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return doc
}

func TestRoundTripIsByteIdentical(t *testing.T) {
	if got := parse(t, tricky).Bytes(); !bytes.Equal(got, []byte(tricky)) {
		t.Fatalf("written back differently:\n%q\n%q", got, tricky)
	}
}

func TestReadsValues(t *testing.T) {
	root := parse(t, tricky).Root()
	p := root.Find("w:p")
	if v, _ := p.Attr("x:a"); v != "1 & 2" {
		t.Errorf("attribute = %q", v)
	}
	if got := p.Text(); got != "  café <world>  " {
		t.Errorf("text = %q", got)
	}
	if got := root.Find("x:unknown").Namespace(); got != "urn:x" {
		t.Errorf("namespace = %q", got)
	}
	if got := root.Find("x:unknown").Text(); got != "a<b" {
		t.Errorf("cdata = %q", got)
	}
}

func TestChangeTouchesOnlyTheChangedNode(t *testing.T) {
	doc := parse(t, tricky)
	doc.Root().Find("w:t").SetText("A & B < C")

	want := strings.Replace(tricky, "  café &lt;world&gt;  ", "A &amp; B &lt; C", 1)
	if got := string(doc.Bytes()); got != want {
		t.Fatalf("changed more than it should:\n%q", got)
	}
}

func TestEdits(t *testing.T) {
	tests := []struct {
		name string
		edit func(root *Node)
		want string
	}{
		{"append to <a/>", func(r *Node) { r.Find("b").Append(NewText("x")) }, `<r><b k="1">x</b><c/></r>`},
		{"attribute", func(r *Node) { r.Find("b").SetAttr("k", `"<`) }, `<r><b k="&quot;&lt;"/><c/></r>`},
		{"remove attribute", func(r *Node) { r.Find("b").RemoveAttr("k") }, `<r><b/><c/></r>`},
		{"remove", func(r *Node) { r.Find("b").Remove() }, `<r><c/></r>`},
		{"insert after", func(r *Node) { r.Find("b").InsertAfter(NewElement("d")) }, `<r><b k='1'/><d/><c/></r>`},
		{"move sibling", func(r *Node) { r.Find("c").InsertBefore(r.Find("b")) }, `<r><b k='1'/><c/></r>`},
		{"swap order", func(r *Node) { r.Append(r.Find("b")) }, `<r><c/><b k='1'/></r>`},
		{"replace", func(r *Node) { r.Find("b").ReplaceWith(NewElement("x"), NewElement("y")) }, `<r><x/><y/><c/></r>`},
		{"clone", func(r *Node) { r.Append(r.Find("b").Clone()) }, `<r><b k='1'/><c/><b k='1'/></r>`},
		{"does not go inside itself", func(r *Node) { r.Find("b").Append(r) }, `<r><b k='1'/><c/></r>`},
		{"forbidden character", func(r *Node) { r.Find("c").SetText("a\x00b") }, "<r><b k='1'/><c>a�b</c></r>"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			doc := parse(t, `<r><b k='1'/><c/></r>`)
			tc.edit(doc.Root())
			if got := string(doc.Bytes()); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRejects(t *testing.T) {
	tests := map[string]struct {
		input string
		want  error
	}{
		"doctype":        {`<!DOCTYPE r [<!ENTITY a "b">]><r/>`, ErrDTD},
		"doctype inside": {`<r><!DOCTYPE r></r>`, ErrDTD},
		"wrong closing":  {`<a><b></a></b>`, ErrMalformed},
		"not closed":     {`<a><b/>`, ErrMalformed},
		"two roots":      {`<a/><b/>`, ErrMalformed},
		"empty":          {``, ErrMalformed},
		"stray text":     {`<a/>junk`, ErrMalformed},
		"too deep":       {strings.Repeat("<a>", MaxDepth+1) + strings.Repeat("</a>", MaxDepth+1), ErrTooDeep},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := Parse([]byte(tc.input)); !errors.Is(err, tc.want) {
				t.Errorf("error = %v, want %v", err, tc.want)
			}
		})
	}
}

// A DOCTYPE that only points to an external DTD appears in real files.
func TestKeepsExternalDoctype(t *testing.T) {
	const input = `<?xml version="1.0"?><!DOCTYPE math:math PUBLIC "-//W3C//DTD MathML 2.0//EN" "mathml2.dtd"><math:math xmlns:math="urn:m"/>`
	if got := string(parse(t, input).Bytes()); got != input {
		t.Errorf("got %q", got)
	}
}

// Building a big table appends thousands of nodes; it has to stay fast.
func BenchmarkAppend(b *testing.B) {
	for b.Loop() {
		root := NewElement("r")
		for range 10_000 {
			root.Append(NewElement("c"))
		}
	}
}

// The fuzzer looks for inputs where reading and writing changes something.
func FuzzRoundTrip(f *testing.F) {
	f.Add([]byte(tricky))
	f.Add([]byte(`<a b="c"><d/>e</a>`))
	f.Fuzz(func(t *testing.T, data []byte) {
		doc, err := Parse(data)
		if err != nil {
			return
		}
		if got := doc.Bytes(); !bytes.Equal(got, data) {
			t.Fatalf("written back differently: %q -> %q", data, got)
		}
	})
}

// The list Children returns is a picture of that moment: what is done to the
// node afterwards does not show in it.
func TestChildrenListStaysAsItWas(t *testing.T) {
	doc, err := Parse([]byte(`<r><a/><b/><c/></r>`))
	if err != nil {
		t.Fatal(err)
	}
	root := doc.Root()
	names := func(nodes []*Node) string {
		var b strings.Builder
		for _, node := range nodes {
			b.WriteString(node.Name().Local)
		}
		return b.String()
	}

	before := root.Children()
	for _, child := range before {
		if child.Name().Local != "b" {
			child.Remove()
		}
	}
	root.Append(NewElement("d"))
	root.Prepend(NewElement("e"))
	if got := names(before); got != "abc" {
		t.Errorf("list taken before the changes = %q, want abc", got)
	}
	if got := names(root.Children()); got != "ebd" {
		t.Errorf("children = %q, want ebd", got)
	}

	middle := root.Children()
	root.SetText("")
	if got := names(middle); got != "ebd" || len(root.Children()) != 0 {
		t.Errorf("list taken before SetText = %q, children now %d", got, len(root.Children()))
	}

	// A copy has a list of its own.
	root.Append(NewElement("x"), NewElement("y"))
	held := root.Children()
	copied := root.Clone()
	copied.Append(NewElement("z"))
	root.Append(NewElement("w"))
	if names(held) != "xy" || names(copied.Children()) != "xyz" || names(root.Children()) != "xyw" {
		t.Errorf("held %q, copy %q, original %q", names(held), names(copied.Children()), names(root.Children()))
	}
}

func TestIndexFollowsTheNode(t *testing.T) {
	root := NewElement("r")
	var nodes []*Node
	for range 50 {
		node := NewElement("n")
		nodes = append(nodes, node)
		root.Append(node)
	}
	check := func(when string) {
		t.Helper()
		for want, child := range root.Children() {
			if got := child.Index(); got != want {
				t.Fatalf("%s: Index = %d, want %d", when, got, want)
			}
		}
	}
	check("appended")
	for i := 0; i < 50; i += 3 {
		nodes[i].Remove()
	}
	check("some removed")
	if got := nodes[0].Index(); got != -1 {
		t.Errorf("Index of a node without parent = %d, want -1", got)
	}
	for i := 0; i < 50; i += 3 {
		nodes[49].InsertBefore(nodes[i])
		nodes[1].InsertAfter(NewElement("m"))
	}
	root.Prepend(nodes[25])
	check("moved around")
	if got := string(root.Bytes()); strings.Count(got, "<n/>") != 50 || strings.Count(got, "<m/>") != 17 {
		t.Errorf("nodes lost or repeated: %s", got)
	}
}

func TestEachBackwardAndBetween(t *testing.T) {
	doc, err := Parse([]byte(`<r><a/>text<b/><c/></r>`))
	if err != nil {
		t.Fatal(err)
	}
	root := doc.Root()
	var forward, backward string
	for child := range root.Each() {
		forward += child.Name().Local + child.Text()
	}
	for child := range root.Backward() {
		backward += child.Name().Local + child.Text()
		if child.Name().Local == "b" {
			break
		}
	}
	if forward != "atextbc" || backward != "cb" {
		t.Errorf("Each = %q, Backward until b = %q", forward, backward)
	}
	if got := root.ChildrenBetween(1, 3); len(got) != 2 || got[1].Name().Local != "b" {
		t.Errorf("ChildrenBetween(1, 3) = %v", got)
	}
	for _, limits := range [][2]int{{3, 1}, {2, 2}, {9, 12}, {-5, 0}} {
		if got := root.ChildrenBetween(limits[0], limits[1]); got != nil {
			t.Errorf("ChildrenBetween(%d, %d) = %v, want nothing", limits[0], limits[1], got)
		}
	}
	if got := root.ChildrenBetween(-1, 99); len(got) != 4 {
		t.Errorf("ChildrenBetween(-1, 99) holds %d nodes, want 4", len(got))
	}
}

// ChildWith remembers a long list of children, and must forget it whenever one
// of them comes, goes or changes.
func TestChildWithFollowsEveryChange(t *testing.T) {
	root := NewElement("styles")
	for i := range 100 {
		style := NewElement("s:style")
		style.SetAttr("s:name", "N"+strconv.Itoa(i))
		root.Append(style)
		root.Append(NewText("\n"))
	}
	// The slow way, to compare with.
	plain := func(element, value string) *Node {
		for _, child := range root.Children() {
			if got, ok := child.Attr("s:name"); child.Is(element) && ok && got == value {
				return child
			}
		}
		return nil
	}
	check := func(when string) {
		t.Helper()
		for _, value := range []string{"N0", "N7", "N50", "N99", "new", "twice", "renamed", "none", ""} {
			for _, element := range []string{"s:style", "s:other", "style"} {
				if got, want := root.ChildWith(element, "s:name", value), plain(element, value); got != want {
					t.Fatalf("%s: ChildWith(%s, %s) = %p, want %p", when, element, value, got, want)
				}
			}
		}
	}
	check("at first")
	if root.ChildWith("s:style", "s:name", "N7") == nil {
		t.Fatal("N7 not found")
	}

	stamp := root.Stamp()
	root.ChildWith("s:style", "s:name", "N7").SetAttr("s:name", "renamed")
	if root.Stamp() == stamp {
		t.Error("stamp unchanged after an attribute of a child changed")
	}
	check("attribute set")
	root.ChildWith("s:style", "s:name", "N50").Remove()
	check("child removed")
	added := NewElement("s:style")
	added.SetAttr("s:name", "new")
	root.Prepend(added)
	check("child added")
	added.Rename("s:other")
	check("child renamed")
	added.RemoveAttr("s:name")
	check("attribute removed")
	// The first of two with the same value is the one found.
	for range 2 {
		twin := NewElement("s:style")
		twin.SetAttr("s:name", "twice")
		root.Append(twin)
	}
	check("two alike")
	root.ChildWith("s:style", "s:name", "twice").Remove()
	check("first of two removed")

	// A copy does not answer with the nodes of the original.
	copied := root.Clone()
	if got := copied.ChildWith("s:style", "s:name", "N0"); got == nil || got.Parent() != copied {
		t.Errorf("found in the copy: %v, a child of the original", got)
	}
	// Another attribute is another search.
	if got := root.ChildWith("s:style", "s:family", "N0"); got != nil {
		t.Errorf("found by an attribute no child has: %v", got)
	}
	root.SetText("")
	check("emptied")
}

func TestAttrLocal(t *testing.T) {
	root := parse(t, `<a xmlns:val="urn:x" w:val="1" other="2"/>`).Root()
	if got, ok := root.AttrLocal("val"); !ok || got != "1" {
		t.Errorf(`AttrLocal("val") = %q, %v; the declaration of a namespace is not an attribute`, got, ok)
	}
	if got, ok := root.AttrLocal("other"); !ok || got != "2" {
		t.Errorf(`AttrLocal("other") = %q, %v`, got, ok)
	}
	if _, ok := root.AttrLocal("none"); ok {
		t.Error("found an attribute that is not there")
	}
}
