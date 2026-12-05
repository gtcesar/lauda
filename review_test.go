package lauda_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/docx"
	"github.com/gtcesar/lauda/odt"
)

func TestBothFormatsComments(t *testing.T) {
	formats(t, func(t *testing.T, doc lauda.Editor, reopen func() lauda.Editor) {
		body := bodyOf(t, doc)
		p := body.AddText("Carga de 500 kg")
		p.AddComment("Ana").AddText("Conferir ${unidade}.")
		p.AddText(" e depois")
		body.AddText("fim").AddComment("Bia").AddText("Ok")

		again := reopen()
		fill(t, again, map[string]string{"unidade": "a unidade"})
		comments, err := again.Comments()
		if err != nil || len(comments) != 2 {
			t.Fatalf("comentários = %v (%v)", comments, err)
		}
		if c := comments[0]; c.Author != "Ana" || c.Text != "Conferir a unidade." || c.Date.IsZero() {
			t.Errorf("comentário = %+v", c)
		}
		if n, err := again.RemoveComments(); err != nil || n != 2 {
			t.Fatalf("removidos = %d (%v)", n, err)
		}
		if got := text(t, again); got != "Carga de 500 kg e depois\nfim" {
			t.Errorf("texto = %q", got)
		}
		if xml := bodyPart(t, again); strings.Contains(xml, "comment") || strings.Contains(xml, "annotation") {
			t.Error(xml)
		}
	})
}

func TestCommentsOnlyInTheBody(t *testing.T) {
	formats(t, func(t *testing.T, doc lauda.Editor, _ func() lauda.Editor) {
		bodyOf(t, doc).AddText("a").AddComment("x").AddComment("y")
		if err := doc.Save(io.Discard); !errors.Is(err, lauda.ErrUnsupported) {
			t.Errorf("Save = %v", err)
		}
	})
}

// The same document with tracked changes, written as .docx and converted to
// .odt by LibreOffice.
func openChanges(t *testing.T, name string) lauda.Document {
	t.Helper()
	var doc lauda.Document
	var err error
	if strings.HasSuffix(name, ".docx") {
		doc, err = docx.Open("testdata/" + name)
	} else {
		doc, err = odt.Open("testdata/" + name)
	}
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

// The text of the body, without the line of the comment, which each format
// reads in a different place.
func bodyText(t *testing.T, doc lauda.Document) string {
	return strings.Replace(text(t, doc), "\nRevisar o valor.", "", 1)
}

const (
	accepted = "Texto comentado\nO prazo é de dez dias.\nPrimeira metade e segunda metade.\n" +
		"Antes. Parte nova um\nParte nova dois Depois.\nFica também.\nAgora em negrito."
	rejected = "Texto comentado\nO prazo é de trinta dias.\nPrimeira metade \ne segunda metade.\n" +
		"Antes. Depois.\nFica some um\nparágrafo inteiro excluído\nsome dois também.\nAgora em negrito."
)

func TestAcceptAndRejectChanges(t *testing.T) {
	for _, c := range []struct {
		name   string
		accept bool
		want   string
	}{
		{"changes.docx", true, accepted},
		{"changes.docx", false, rejected},
		{"changes.odt", true, accepted},
		{"text-changes.odt", true, accepted},
		{"text-changes.odt", false, rejected},
	} {
		doc := openChanges(t, c.name)
		before, err := doc.Changes()
		if err != nil || len(before) == 0 || before[0].Author != "Bia Exemplo" || before[0].Text != "trinta" || before[0].Kind != lauda.Deletion {
			t.Fatalf("%s: %+v (%v)", c.name, before, err)
		}
		apply := doc.RejectChanges
		if c.accept {
			apply = doc.AcceptChanges
		}
		if n, err := apply(); err != nil || n != len(before) {
			t.Fatalf("%s: %d (%v)", c.name, n, err)
		}
		if got := bodyText(t, doc); got != c.want {
			t.Errorf("%s aceitar=%v:\n got %q\nquero %q", c.name, c.accept, got, c.want)
		}
		if left, err := doc.Changes(); err != nil || len(left) != 0 {
			t.Errorf("%s: sobraram %v (%v)", c.name, left, err)
		}
		if err := doc.Save(io.Discard); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRejectingAFormatChangeIsRefusedInOdt(t *testing.T) {
	doc := openChanges(t, "changes.odt")
	before := text(t, doc)
	if _, err := doc.RejectChanges(); !errors.Is(err, lauda.ErrUnsupported) {
		t.Errorf("err = %v", err)
	}
	if text(t, doc) != before {
		t.Error("o documento mudou")
	}
}

func TestDocxChangesOfTablesPropertiesAndNotes(t *testing.T) {
	const by = ` w:id="1" w:author="a"`
	body := `<w:tbl><w:tblPr/><w:tblGrid><w:gridCol/></w:tblGrid>` +
		`<w:tr><w:tc><w:p><w:r><w:t>fica</w:t></w:r></w:p></w:tc></w:tr>` +
		`<w:tr><w:trPr><w:ins` + by + `/></w:trPr><w:tc><w:p><w:ins` + by + `><w:r><w:t>nova</w:t></w:r></w:ins></w:p></w:tc></w:tr></w:tbl>` +
		`<w:p><w:pPr><w:jc w:val="center"/><w:pPrChange` + by + `><w:pPr><w:jc w:val="right"/></w:pPr></w:pPrChange></w:pPr>` +
		`<w:r><w:rPr><w:b/><w:rPrChange` + by + `><w:rPr><w:i/></w:rPr></w:rPrChange></w:rPr><w:t>x</w:t></w:r></w:p>`

	doc := docxWith(t, body, `<w:p/>`)
	if n, err := doc.RejectChanges(); err != nil || n != 4 {
		t.Fatal(n, err)
	}
	got := part(t, doc, "word/document.xml")
	for _, want := range []string{`<w:pPr><w:jc w:val="right"/></w:pPr>`, `<w:rPr><w:i/></w:rPr>`} {
		if !strings.Contains(got, want) {
			t.Errorf("falta %s em %s", want, got)
		}
	}
	if strings.Contains(got, "nova") || strings.Count(got, "<w:tr>") != 1 {
		t.Error(got)
	}

	doc = docxWith(t, body, `<w:p/>`)
	if _, err := doc.AcceptChanges(); err != nil {
		t.Fatal(err)
	}
	got = part(t, doc, "word/document.xml")
	if !strings.Contains(got, "nova") || !strings.Contains(got, `<w:jc w:val="center"/>`) || strings.Contains(got, "Change") || strings.Contains(got, "w:ins") {
		t.Error(got)
	}
}

// Rejecting inserted text also takes away the note it brought.
func TestRejectedContentTakesItsNotes(t *testing.T) {
	doc, body := blank(t)
	body.AddText("fica").AddFootnote().AddText("nota")
	xml := part(t, doc, "word/document.xml")
	start := strings.Index(xml, `<w:r><w:rPr><w:rStyle`)
	end := strings.Index(xml, `</w:p>`)
	changed := xml[:start] + `<w:ins w:id="9" w:author="a">` + xml[start:end] + `</w:ins>` + xml[end:]
	var saved bytes.Buffer
	if err := doc.Save(&saved); err != nil {
		t.Fatal(err)
	}
	again, err := docx.OpenBytes(replaceInZip(t, saved.Bytes(), "word/document.xml", changed))
	if err != nil {
		t.Fatal(err)
	}
	if n, err := again.RejectChanges(); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if got := text(t, again); got != "fica" {
		t.Errorf("texto = %q", got)
	}
}

const controls = `<w:p><w:r><w:t>Cliente: </w:t></w:r><w:sdt><w:sdtPr><w:alias w:val="Nome do cliente"/><w:tag w:val="cliente"/><w:showingPlcHdr/><w:text/></w:sdtPr>` +
	`<w:sdtContent><w:r><w:rPr><w:rStyle w:val="PlaceholderText"/></w:rPr><w:t>Clique aqui</w:t></w:r></w:sdtContent></w:sdt></w:p>` +
	`<w:sdt><w:sdtPr><w:tag w:val="parecer"/></w:sdtPr><w:sdtContent><w:p><w:pPr><w:jc w:val="center"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>antigo</w:t></w:r></w:p><w:p><w:r><w:t>resto</w:t></w:r></w:p></w:sdtContent></w:sdt>` +
	`<w:tbl><w:tr><w:sdt><w:sdtPr><w:tag w:val="data"/><w:date w:fullDate="2020-01-01T00:00:00Z"/></w:sdtPr><w:sdtContent><w:tc><w:tcPr/><w:p><w:r><w:t>01/01/2020</w:t></w:r></w:p></w:tc></w:sdtContent></w:sdt></w:tr></w:tbl>` +
	`<w:p><w:sdt><w:sdtPr><w:tag w:val="foto"/><w:picture/></w:sdtPr><w:sdtContent><w:r><w:t/></w:r></w:sdtContent></w:sdt></w:p>`

func TestDocxContentControls(t *testing.T) {
	doc := docxWith(t, controls, `<w:p/>`)
	found, err := doc.Controls()
	if err != nil || len(found) != 4 {
		t.Fatal(found, err)
	}
	if want := (docx.Control{Tag: "cliente", Title: "Nome do cliente", Type: "text"}); found[0] != want {
		t.Errorf("controle = %+v", found[0])
	}
	if found[1].Type != "richText" || found[1].Text != "antigo\nresto" || found[2].Type != "date" {
		t.Errorf("controles = %+v", found)
	}
	for name, value := range map[string]string{"Nome do cliente": "Acme", "parecer": "Aprovado", "data": "05/12/2026"} {
		if n, err := doc.SetControl(name, value); err != nil || n != 1 {
			t.Fatal(name, n, err)
		}
	}
	got := part(t, doc, "word/document.xml")
	for _, want := range []string{
		`<w:sdtContent><w:r><w:t>Acme</w:t></w:r></w:sdtContent>`,
		`<w:sdtContent><w:p><w:pPr><w:jc w:val="center"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>Aprovado</w:t></w:r></w:p></w:sdtContent>`,
		`<w:tc><w:tcPr/><w:p><w:r><w:t>05/12/2026</w:t></w:r></w:p></w:tc>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("falta %s em %s", want, got)
		}
	}
	if strings.Contains(got, "showingPlcHdr") || strings.Contains(got, "fullDate") {
		t.Error(got)
	}
	if _, err := doc.SetControl("foto", "x"); !errors.Is(err, lauda.ErrUnsupported) {
		t.Errorf("imagem: %v", err)
	}
	if n, err := doc.SetControl("nada", "x"); err != nil || n != 0 {
		t.Error(n, err)
	}
}

// replaceInZip rewrites one file of a package.
func replaceInZip(t *testing.T, data []byte, name, content string) []byte {
	t.Helper()
	source, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{name: content}
	for _, file := range source.File {
		if file.Name == name {
			continue
		}
		r, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		all, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		r.Close()
		files[file.Name] = string(all)
	}
	return zipOf(t, files)
}
