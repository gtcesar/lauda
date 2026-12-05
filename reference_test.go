package lauda_test

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/docx"
	"github.com/gtcesar/lauda/odt"
)

// The part where each format keeps the body, and the one with the footnotes.
func bodyPart(t *testing.T, doc lauda.Editor) string {
	if doc.Format() == lauda.DOCX {
		return part(t, doc, "word/document.xml")
	}
	return part(t, doc, "content.xml")
}

func TestBothFormatsLinksAndBookmarks(t *testing.T) {
	formats(t, func(t *testing.T, doc lauda.Editor, reopen func() lauda.Editor) {
		body := bodyOf(t, doc)
		body.AddParagraph().AddText("veja ").
			AddLink("https://example.com/a b", "o site").AddText(" e ").
			AddLink("#anexo", "o anexo").AddLink("https://example.com/a b", " de novo")
		body.AddHeading(1, "Anexo").AddBookmark("anexo")

		again := reopen()
		if got := text(t, again); got != "veja o site e o anexo de novo\nAnexo" {
			t.Errorf("texto = %q", got)
		}
		xml := bodyPart(t, again)
		want := []string{`xlink:href="https://example.com/a%20b"`, `xlink:href="#anexo"`, `text:name="anexo"`}
		if again.Format() == lauda.DOCX {
			want = []string{`r:id="rId`, `w:anchor="anexo"`, `w:name="anexo"`}
			rels := part(t, again, "word/_rels/document.xml.rels")
			if strings.Count(rels, `Target="https://example.com/a%20b" TargetMode="External"`) != 1 {
				t.Error(rels)
			}
		}
		for _, w := range want {
			if !strings.Contains(xml, w) {
				t.Errorf("falta %s em %s", w, xml)
			}
		}
	})
}

func TestBothFormatsNotes(t *testing.T) {
	formats(t, func(t *testing.T, doc lauda.Editor, reopen func() lauda.Editor) {
		p := bodyOf(t, doc).AddText("valor ${v}")
		p.AddFootnote().AddText("fonte ${v}")
		p.AddFootnote().AddText("segunda")
		p.AddEndnote().AddText("no fim")

		again := reopen()
		if n := fill(t, again, map[string]string{"v": "X"}); n != 2 {
			t.Errorf("preenchidas = %d", n)
		}
		got := text(t, again)
		for _, want := range []string{"valor X", "fonte X", "segunda", "no fim"} {
			if !strings.Contains(got, want) {
				t.Errorf("falta %q em %q", want, got)
			}
		}
		// The lines drawn above the notes are not paragraphs of the text.
		if strings.Count(got, "\n") != 3 {
			t.Errorf("linhas sobrando: %q", got)
		}
	})
}

func TestBothFormatsTableOfContents(t *testing.T) {
	formats(t, func(t *testing.T, doc lauda.Editor, reopen func() lauda.Editor) {
		body := bodyOf(t, doc)
		body.AddText("${sumario}")
		// The headings come after the table of contents.
		if n, err := doc.SetBlock("sumario", func(c lauda.Container) {
			c.AddTOC(lauda.TOCStyle{Title: "Sumário", MaxLevel: 2})
		}); err != nil || n != 1 {
			t.Fatal(n, err)
		}
		body.AddHeading(1, "Um")
		body.AddHeading(2, "Dois")
		body.AddHeading(3, "Três")

		if err := doc.Save(io.Discard); err != nil {
			t.Fatal(err)
		}
		body.AddHeading(1, "Quatro")

		again := reopen() // saved a second time: nothing may be repeated
		got := text(t, again)
		for entry, want := range map[string]int{"Sumário": 1, "Um": 2, "Dois": 2, "Três": 1, "Quatro": 2} {
			if n := strings.Count(got, entry); n != want {
				t.Errorf("%q aparece %d vezes, quero %d: %q", entry, n, want, got)
			}
		}
		if xml := bodyPart(t, again); strings.Count(xml, `:name="_Toc000000001"`) != 1 {
			t.Error(xml)
		}
	})
}

func TestBothFormatsRefuseBadReferences(t *testing.T) {
	for name, c := range map[string]struct {
		want error
		do   func(lauda.Editor, lauda.Container)
	}{
		"nome":  {lauda.ErrInvalidReference, func(_ lauda.Editor, b lauda.Container) { b.AddParagraph().AddBookmark("com espaço") }},
		"igual": {lauda.ErrInvalidReference, func(_ lauda.Editor, b lauda.Container) { b.AddParagraph().AddBookmark("a").AddBookmark("a") }},
		"link":  {lauda.ErrInvalidReference, func(_ lauda.Editor, b lauda.Container) { b.AddParagraph().AddLink("", "x") }},
		"nível": {lauda.ErrInvalidStyle, func(_ lauda.Editor, b lauda.Container) { b.AddTOC(lauda.TOCStyle{MinLevel: 3, MaxLevel: 2}) }},
		"nota na nota": {lauda.ErrUnsupported, func(_ lauda.Editor, b lauda.Container) {
			b.AddParagraph().AddFootnote().AddFootnote().AddText("x")
		}},
		"nota no cabeçalho": {lauda.ErrUnsupported, func(d lauda.Editor, _ lauda.Container) {
			section, _ := d.Section()
			header, _ := section.Header()
			header.AddParagraph().AddEndnote().AddText("x")
		}},
	} {
		t.Run(name, func(t *testing.T) {
			formats(t, func(t *testing.T, doc lauda.Editor, _ func() lauda.Editor) {
				c.do(doc, bodyOf(t, doc))
				if err := doc.Save(io.Discard); !errors.Is(err, c.want) {
					t.Errorf("Save = %v, quero %v", err, c.want)
				}
			})
		})
	}
}

func TestReferencesInTheTemplatesOfTheEditors(t *testing.T) {
	for _, name := range []string{"minimo.docx", "libreoffice.docx", "template.docx", "minimo.odt", "libreoffice.odt", "template.odt"} {
		var doc lauda.Editor
		var err error
		if strings.HasSuffix(name, ".docx") {
			doc, err = docx.Open("testdata/" + name)
		} else {
			doc, err = odt.Open("testdata/" + name)
		}
		if err != nil {
			t.Fatal(name, err)
		}
		body := bodyOf(t, doc)
		body.AddTOC()
		body.AddHeading(1, "acrescentado")
		p := body.AddParagraph().AddLink("https://example.com", "link").AddBookmark("fim")
		p.AddFootnote().AddText("nota nova")
		if err := doc.Save(io.Discard); err != nil {
			t.Fatal(name, err)
		}
		got := text(t, doc)
		if strings.Count(got, "acrescentado") < 2 || !strings.Contains(got, "nota nova") {
			t.Errorf("%s: %q", name, got)
		}
	}
}
