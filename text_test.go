package lauda_test

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/docx"
	"github.com/gtcesar/lauda/odt"
)

const wordNS = `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"`

// docxWith builds a .docx whose body is the given XML, with an optional header.
func docxWith(t *testing.T, body, header string) *docx.Document {
	t.Helper()
	doc, err := docx.OpenBytes(zipOf(t, map[string]string{
		"[Content_Types].xml":          `<Types><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`,
		"_rels/.rels":                  `<Relationships><Relationship Id="r1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`,
		"word/_rels/document.xml.rels": `<Relationships><Relationship Id="h1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/header" Target="header1.xml"/></Relationships>`,
		"word/document.xml":            `<w:document ` + wordNS + `><w:body>` + body + `</w:body></w:document>`,
		"word/header1.xml":             `<w:hdr ` + wordNS + `>` + header + `</w:hdr>`,
	}))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func odtWith(t *testing.T, body string) *odt.Document {
	t.Helper()
	doc, err := odt.OpenBytes(zipOf(t, map[string]string{
		"mimetype":              "application/vnd.oasis.opendocument.text",
		"META-INF/manifest.xml": `<manifest/>`,
		"content.xml": `<office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"><office:body><office:text>` +
			body + `</office:text></office:body></office:document-content>`,
	}))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func part(t *testing.T, doc lauda.Document, name string) string {
	t.Helper()
	data, err := doc.Part(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func fill(t *testing.T, doc lauda.Document, values map[string]string) int {
	t.Helper()
	n, err := doc.SetValues(values)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func text(t *testing.T, doc lauda.Document) string {
	t.Helper()
	s, err := doc.Text()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestDocxJoinsAMarkSplitIntoRuns(t *testing.T) {
	doc := docxWith(t,
		`<w:p><w:r><w:t xml:space="preserve">Cliente: $</w:t></w:r><w:proofErr w:type="spellStart"/><w:r><w:rPr><w:b/></w:rPr><w:t>{no</w:t></w:r><w:r><w:t>me} fim</w:t></w:r></w:p>`,
		`<w:p><w:r><w:t>${nome}</w:t></w:r></w:p>`)

	names, err := doc.Variables()
	if err != nil || !slices.Equal(names, []string{"nome"}) {
		t.Fatalf("variáveis = %v, %v", names, err)
	}
	if n := fill(t, doc, map[string]string{"${nome}": "Ana & Cia"}); n != 2 {
		t.Errorf("trocas = %d", n)
	}
	if got := text(t, doc); got != "Ana & Cia\nCliente: Ana & Cia fim" {
		t.Errorf("texto = %q", got)
	}
	// The bold run stays, now empty: the value takes the format where the mark began.
	if got := part(t, doc, "word/document.xml"); !strings.Contains(got, `Cliente: Ana &amp; Cia</w:t>`) || !strings.Contains(got, `<w:b/>`) {
		t.Errorf("xml = %s", got)
	}
}

func TestDocxValueWithBreaksAndTabs(t *testing.T) {
	doc := docxWith(t, `<w:p><w:r><w:t>[${v}]</w:t></w:r></w:p>`, "")
	fill(t, doc, map[string]string{"v": "a\r\nb\tc "})

	got := part(t, doc, "word/document.xml")
	want := `<w:r><w:t>[a</w:t><w:br/><w:t>b</w:t><w:tab/><w:t>c ]</w:t></w:r>`
	if !strings.Contains(got, want) {
		t.Errorf("xml = %s", got)
	}
}

func TestValuesAreNeverFilledAgain(t *testing.T) {
	doc := docxWith(t, `<w:p><w:r><w:t>${a} ${b} ${c}</w:t></w:r></w:p>`, "")
	fill(t, doc, map[string]string{"a": "${b}", "b": "2"})
	if got := text(t, doc); got != "${b} 2 ${c}" {
		t.Errorf("texto = %q", got)
	}
}

func TestDocxLeavesWhatIsNotAMark(t *testing.T) {
	// Split by a break, deleted by a tracked change, and inside a field code.
	body := `<w:p><w:r><w:t>${a</w:t><w:br/><w:t>b}</w:t></w:r></w:p>` +
		`<w:p><w:del><w:r><w:delText>${x}</w:delText></w:r></w:del><w:r><w:instrText>${y}</w:instrText></w:r></w:p>` +
		`<w:p><w:r><w:t>${c</w:t><w:fldChar w:fldCharType="begin"/><w:t>d}</w:t></w:r></w:p>`
	doc := docxWith(t, body, "")
	before := part(t, doc, "word/document.xml")

	if names, _ := doc.Variables(); len(names) != 0 {
		t.Errorf("variáveis = %v", names)
	}
	fill(t, doc, map[string]string{"ab": "1", "x": "2", "y": "3", "cd": "4"})
	if part(t, doc, "word/document.xml") != before {
		t.Error("documento mudou")
	}
}

func TestDocxFillsBothCopiesOfATextBox(t *testing.T) {
	box := `<w:txbxContent><w:p><w:r><w:t>${caixa}</w:t></w:r></w:p></w:txbxContent>`
	body := `<w:p><w:r><mc:AlternateContent xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006"><mc:Choice Requires="wps">` +
		box + `</mc:Choice><mc:Fallback>` + box + `</mc:Fallback></mc:AlternateContent></w:r></w:p>`
	doc := docxWith(t, body, "")

	if n := fill(t, doc, map[string]string{"caixa": "ok"}); n != 1 {
		t.Errorf("trocas contadas = %d", n)
	}
	if got := part(t, doc, "word/document.xml"); strings.Count(got, ">ok<") != 2 {
		t.Errorf("xml = %s", got)
	}
}

func TestOdtMarksSpansAndSpaces(t *testing.T) {
	doc := odtWith(t, `<text:h>Pedido ${num}</text:h><text:p>Olá $<text:span text:style-name="T1">{no</text:span>me}<text:s text:c="2"/>fim</text:p>`)

	names, err := doc.Variables()
	if err != nil || !slices.Equal(names, []string{"num", "nome"}) {
		t.Fatalf("variáveis = %v, %v", names, err)
	}
	fill(t, doc, map[string]string{"num": "7", "nome": " Ana   Lima\nfim\t<ok>"})

	if got := text(t, doc); got != "Pedido 7\nOlá  Ana   Lima\nfim\t<ok>  fim" {
		t.Errorf("texto = %q", got)
	}
	got := part(t, doc, "content.xml")
	for _, want := range []string{`<text:line-break/>`, `<text:tab/>`, `<text:s text:c="2"/>`, `&lt;ok&gt;`} {
		if !strings.Contains(got, want) {
			t.Errorf("falta %s em %s", want, got)
		}
	}
}

// Line breaks used only to indent the XML must not become real breaks.
func TestOdtIgnoresFormattingWhiteSpace(t *testing.T) {
	doc := odtWith(t, "<text:p>um\n      dois ${v}</text:p>")
	fill(t, doc, map[string]string{"v": "3"})
	if got := part(t, doc, "content.xml"); !strings.Contains(got, "<text:p>um dois 3</text:p>") {
		t.Errorf("xml = %s", got)
	}
}

// Filling the real templates and opening the result again.
func TestTemplates(t *testing.T) {
	for _, path := range []string{"testdata/template.docx", "testdata/template.odt"} {
		doc, err := openAs(path)
		if err != nil {
			t.Fatal(err)
		}
		names, err := doc.Variables()
		if err != nil {
			t.Fatal(err)
		}
		values := map[string]string{}
		for _, name := range names {
			values[name] = "valor de " + name
		}
		fill(t, doc, values)

		var saved bytes.Buffer
		if err := doc.Save(&saved); err != nil {
			t.Fatal(err)
		}
		if left, _ := doc.Variables(); len(left) != 0 || len(names) < 4 {
			t.Errorf("%s: marcas %v, sobraram %v", path, names, left)
		}
	}
}
