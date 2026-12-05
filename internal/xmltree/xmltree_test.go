package xmltree

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

// An XML with everything that tends to get lost: BOM, declaration, prefixes,
// single quotes, entities, CDATA, comment, spaces and unknown elements.
const tricky = "\xEF\xBB\xBF<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"yes\"?>\r\n" +
	`<w:doc xmlns:w="urn:w" xmlns:x='urn:x'><!-- nota -->
  <w:p x:a='1 &amp; 2'  w:b="&#233;"><w:t xml:space="preserve">  olá &lt;mundo&gt;  </w:t></w:p>
  <x:desconhecido><![CDATA[a<b]]></x:desconhecido><w:vazio /><w:par></w:par>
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
		t.Fatalf("regravado diferente:\n%q\n%q", got, tricky)
	}
}

func TestReadsValues(t *testing.T) {
	root := parse(t, tricky).Root()
	p := root.Find("w:p")
	if v, _ := p.Attr("x:a"); v != "1 & 2" {
		t.Errorf("atributo = %q", v)
	}
	if got := p.Text(); got != "  olá <mundo>  " {
		t.Errorf("texto = %q", got)
	}
	if got := root.Find("x:desconhecido").Namespace(); got != "urn:x" {
		t.Errorf("namespace = %q", got)
	}
	if got := root.Find("x:desconhecido").Text(); got != "a<b" {
		t.Errorf("cdata = %q", got)
	}
}

func TestChangeTouchesOnlyTheChangedNode(t *testing.T) {
	doc := parse(t, tricky)
	doc.Root().Find("w:t").SetText("A & B < C")

	want := strings.Replace(tricky, "  olá &lt;mundo&gt;  ", "A &amp; B &lt; C", 1)
	if got := string(doc.Bytes()); got != want {
		t.Fatalf("mudou mais do que devia:\n%q", got)
	}
}

func TestEdits(t *testing.T) {
	tests := []struct {
		name string
		edit func(root *Node)
		want string
	}{
		{"append em <a/>", func(r *Node) { r.Find("b").Append(NewText("x")) }, `<r><b k="1">x</b><c/></r>`},
		{"atributo", func(r *Node) { r.Find("b").SetAttr("k", `"<`) }, `<r><b k="&quot;&lt;"/><c/></r>`},
		{"remove atributo", func(r *Node) { r.Find("b").RemoveAttr("k") }, `<r><b/><c/></r>`},
		{"remove", func(r *Node) { r.Find("b").Remove() }, `<r><c/></r>`},
		{"insere depois", func(r *Node) { r.Find("b").InsertAfter(NewElement("d")) }, `<r><b k='1'/><d/><c/></r>`},
		{"move irmão", func(r *Node) { r.Find("c").InsertBefore(r.Find("b")) }, `<r><b k='1'/><c/></r>`},
		{"troca ordem", func(r *Node) { r.Append(r.Find("b")) }, `<r><c/><b k='1'/></r>`},
		{"substitui", func(r *Node) { r.Find("b").ReplaceWith(NewElement("x"), NewElement("y")) }, `<r><x/><y/><c/></r>`},
		{"clona", func(r *Node) { r.Append(r.Find("b").Clone()) }, `<r><b k='1'/><c/><b k='1'/></r>`},
		{"não entra em si mesmo", func(r *Node) { r.Find("b").Append(r) }, `<r><b k='1'/><c/></r>`},
		{"caractere proibido", func(r *Node) { r.Find("c").SetText("a\x00b") }, "<r><b k='1'/><c>a�b</c></r>"},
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
		"doctype":           {`<!DOCTYPE r [<!ENTITY a "b">]><r/>`, ErrDTD},
		"doctype no meio":   {`<r><!DOCTYPE r></r>`, ErrDTD},
		"fechamento errado": {`<a><b></a></b>`, ErrMalformed},
		"sem fechar":        {`<a><b/>`, ErrMalformed},
		"duas raízes":       {`<a/><b/>`, ErrMalformed},
		"vazio":             {``, ErrMalformed},
		"texto solto":       {`<a/>lixo`, ErrMalformed},
		"fundo demais":      {strings.Repeat("<a>", MaxDepth+1) + strings.Repeat("</a>", MaxDepth+1), ErrTooDeep},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := Parse([]byte(tc.input)); !errors.Is(err, tc.want) {
				t.Errorf("erro = %v, quero %v", err, tc.want)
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
			t.Fatalf("regravado diferente: %q -> %q", data, got)
		}
	})
}
