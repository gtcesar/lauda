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
		body.AddParagraph().AddText("see ").
			AddLink("https://example.com/a b", "the site").AddText(" and ").
			AddLink("#appendix", "the appendix").AddLink("https://example.com/a b", " again")
		body.AddHeading(1, "Appendix").AddBookmark("appendix")

		again := reopen()
		if got := text(t, again); got != "see the site and the appendix again\nAppendix" {
			t.Errorf("text = %q", got)
		}
		xml := bodyPart(t, again)
		want := []string{`xlink:href="https://example.com/a%20b"`, `xlink:href="#appendix"`, `text:name="appendix"`}
		if again.Format() == lauda.DOCX {
			want = []string{`r:id="rId`, `w:anchor="appendix"`, `w:name="appendix"`}
			rels := part(t, again, "word/_rels/document.xml.rels")
			if strings.Count(rels, `Target="https://example.com/a%20b" TargetMode="External"`) != 1 {
				t.Error(rels)
			}
		}
		for _, w := range want {
			if !strings.Contains(xml, w) {
				t.Errorf("missing %s in %s", w, xml)
			}
		}
	})
}

func TestBothFormatsNotes(t *testing.T) {
	formats(t, func(t *testing.T, doc lauda.Editor, reopen func() lauda.Editor) {
		p := bodyOf(t, doc).AddText("amount ${v}")
		p.AddFootnote().AddText("source ${v}")
		p.AddFootnote().AddText("second")
		p.AddEndnote().AddText("at the end")

		again := reopen()
		if n := fill(t, again, map[string]string{"v": "X"}); n != 2 {
			t.Errorf("filled = %d", n)
		}
		got := text(t, again)
		for _, want := range []string{"amount X", "source X", "second", "at the end"} {
			if !strings.Contains(got, want) {
				t.Errorf("missing %q in %q", want, got)
			}
		}
		// The lines drawn above the notes are not paragraphs of the text.
		if strings.Count(got, "\n") != 3 {
			t.Errorf("extra lines: %q", got)
		}
	})
}

func TestBothFormatsTableOfContents(t *testing.T) {
	formats(t, func(t *testing.T, doc lauda.Editor, reopen func() lauda.Editor) {
		body := bodyOf(t, doc)
		body.AddText("${toc}")
		// The headings come after the table of contents.
		if n, err := doc.SetBlock("toc", func(c lauda.Container) {
			c.AddTOC(lauda.TOCStyle{Title: "Contents", MaxLevel: 2})
		}); err != nil || n != 1 {
			t.Fatal(n, err)
		}
		body.AddHeading(1, "One")
		body.AddHeading(2, "Two")
		body.AddHeading(3, "Three")

		if err := doc.Save(io.Discard); err != nil {
			t.Fatal(err)
		}
		body.AddHeading(1, "Four")

		again := reopen() // saved a second time: nothing may be repeated
		got := text(t, again)
		for entry, want := range map[string]int{"Contents": 1, "One": 2, "Two": 2, "Three": 1, "Four": 2} {
			if n := strings.Count(got, entry); n != want {
				t.Errorf("%q appears %d times, want %d: %q", entry, n, want, got)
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
		"name":  {lauda.ErrInvalidReference, func(_ lauda.Editor, b lauda.Container) { b.AddParagraph().AddBookmark("with space") }},
		"same":  {lauda.ErrInvalidReference, func(_ lauda.Editor, b lauda.Container) { b.AddParagraph().AddBookmark("a").AddBookmark("a") }},
		"link":  {lauda.ErrInvalidReference, func(_ lauda.Editor, b lauda.Container) { b.AddParagraph().AddLink("", "x") }},
		"level": {lauda.ErrInvalidStyle, func(_ lauda.Editor, b lauda.Container) { b.AddTOC(lauda.TOCStyle{MinLevel: 3, MaxLevel: 2}) }},
		"note in a note": {lauda.ErrUnsupported, func(_ lauda.Editor, b lauda.Container) {
			b.AddParagraph().AddFootnote().AddFootnote().AddText("x")
		}},
		"note in the header": {lauda.ErrUnsupported, func(d lauda.Editor, _ lauda.Container) {
			section, _ := d.Section()
			header, _ := section.Header()
			header.AddParagraph().AddEndnote().AddText("x")
		}},
	} {
		t.Run(name, func(t *testing.T) {
			formats(t, func(t *testing.T, doc lauda.Editor, _ func() lauda.Editor) {
				c.do(doc, bodyOf(t, doc))
				if err := doc.Save(io.Discard); !errors.Is(err, c.want) {
					t.Errorf("Save = %v, want %v", err, c.want)
				}
			})
		})
	}
}

func TestReferencesInTheTemplatesOfTheEditors(t *testing.T) {
	for _, name := range []string{"minimal.docx", "libreoffice.docx", "template.docx", "minimal.odt", "libreoffice.odt", "template.odt"} {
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
		body.AddHeading(1, "added")
		p := body.AddParagraph().AddLink("https://example.com", "link").AddBookmark("end")
		p.AddFootnote().AddText("new note")
		if err := doc.Save(io.Discard); err != nil {
			t.Fatal(name, err)
		}
		got := text(t, doc)
		if strings.Count(got, "added") < 2 || !strings.Contains(got, "new note") {
			t.Errorf("%s: %q", name, got)
		}
	}
}
