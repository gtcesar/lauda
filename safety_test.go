package lauda_test

// Tests for ways of losing content, crashing or exposing a file.

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/docx"
	"github.com/gtcesar/lauda/odt"
)

const changeInfo = `<office:change-info><creator>A</creator><date>2026-01-01T00:00:00</date></office:change-info>`

// A part whose root is the paragraph itself is broken, but must not crash.
func TestSetBlockOnAParagraphWithoutParent(t *testing.T) {
	word := zipOf(t, map[string]string{
		"[Content_Types].xml": `<Types><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`,
		"_rels/.rels":         `<Relationships><Relationship Id="r1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`,
		"word/document.xml":   `<w:p ` + wordNS + `><w:r><w:t>${x}</w:t></w:r></w:p>`,
	})
	open := zipOf(t, map[string]string{
		"mimetype":              "application/vnd.oasis.opendocument.text",
		"META-INF/manifest.xml": `<manifest/>`,
		"content.xml":           `<text:p xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0">${x}</text:p>`,
	})
	d, err := docx.OpenBytes(word)
	if err != nil {
		t.Fatal(err)
	}
	o, err := odt.OpenBytes(open)
	if err != nil {
		t.Fatal(err)
	}
	for _, doc := range []lauda.Editor{d, o} {
		if _, err := doc.SetBlock("x", func(c lauda.Container) { c.AddText("y") }); !errors.Is(err, lauda.ErrWrongFormat) {
			t.Errorf("%s: %v", doc.Format(), err)
		}
	}
}

// A paragraph that holds more than the mark is not thrown away.
func TestSetBlockKeepsWhatSharesTheParagraph(t *testing.T) {
	extras := map[string]func(*testing.T, lauda.Paragraph){
		"image":    func(t *testing.T, p lauda.Paragraph) { p.AddImage(pngOf(t, 4, 4)) },
		"footnote": func(_ *testing.T, p lauda.Paragraph) { p.AddFootnote().AddText("note") },
		"endnote":  func(_ *testing.T, p lauda.Paragraph) { p.AddEndnote().AddText("note") },
		"comment":  func(_ *testing.T, p lauda.Paragraph) { p.AddComment("A").AddText("comment") },
	}
	for name, add := range extras {
		t.Run(name, func(t *testing.T) {
			formats(t, func(t *testing.T, doc lauda.Editor, _ func() lauda.Editor) {
				body := bodyOf(t, doc)
				// A first mark that could be replaced: nothing may change at all.
				body.AddText("${block}")
				add(t, body.AddText("${block}"))
				before := bodyPart(t, doc)
				n, err := doc.SetBlock("block", func(c lauda.Container) { c.AddText("new") })
				if n != 0 || !errors.Is(err, lauda.ErrUnsupported) {
					t.Fatal(n, err)
				}
				if after := bodyPart(t, doc); after != before {
					t.Errorf("document changed:\n%s", after)
				}
			})
		})
	}
}

func TestSetBlockKeepsPageBreaks(t *testing.T) {
	formats(t, func(t *testing.T, doc lauda.Editor, _ func() lauda.Editor) {
		body := bodyOf(t, doc)
		body.AddText("first")
		body.AddParagraph(lauda.ParagraphStyle{PageBreakBefore: true}).AddText("${x}")
		if n, err := doc.SetBlock("x", func(c lauda.Container) { c.AddText("new") }); n != 1 || err != nil {
			t.Fatal(n, err)
		}
		got := bodyPart(t, doc)
		// The paragraph that carries the break stays, before the new content.
		mark := `<w:pageBreakBefore/>`
		if doc.Format() == lauda.ODT {
			mark = `<text:p text:style-name=`
		}
		if i := strings.Index(got, mark); i < 0 || i > strings.Index(got, ">new<") {
			t.Errorf("page break lost: %s", got)
		}
	})
	// A break typed inside the paragraph cannot be kept, so nothing is done.
	doc := docxWith(t, `<w:p><w:r><w:t>${x}</w:t><w:br w:type="page"/></w:r></w:p>`, `<w:p/>`)
	if _, err := doc.SetBlock("x", func(c lauda.Container) {}); !errors.Is(err, lauda.ErrUnsupported) {
		t.Error(err)
	}
}

func odtChanges(ids []string, body string) string {
	regions := ""
	for _, id := range ids {
		regions += `<text:changed-region text:id="` + id + `"><text:insertion>` + changeInfo + `</text:insertion></text:changed-region>`
	}
	return `<text:tracked-changes>` + regions + `</text:tracked-changes>` + body
}

func TestRejectingInsertionsOutOfOrderInOdt(t *testing.T) {
	doc := odtWith(t, odtChanges([]string{"a"},
		`<text:p>one <text:change-end text:change-id="a"/> end</text:p><text:p>two <text:change-start text:change-id="a"/> end</text:p><text:p>three</text:p>`))
	before := text(t, doc)
	if n, err := doc.RejectChanges(); n != 0 || !errors.Is(err, lauda.ErrUnsupported) {
		t.Error(n, err)
	}
	if got := text(t, doc); got != before {
		t.Errorf("text = %q", got)
	}
}

func TestRejectingOverlappingInsertionsInOdt(t *testing.T) {
	start := func(id string) string { return `<text:change-start text:change-id="` + id + `"/>` }
	end := func(id string) string { return `<text:change-end text:change-id="` + id + `"/>` }
	for name, body := range map[string]string{
		"crossed": `<text:p>Keep ` + start("a") + `one ` + start("b") + `two ` + end("a") + `three ` + end("b") + `End</text:p>`,
		"nested":  `<text:p>Keep ` + start("a") + `one ` + start("b") + `two ` + end("b") + `three ` + end("a") + `End</text:p>`,
		"across":  `<text:p>Keep ` + start("a") + `one</text:p><text:p>` + start("b") + `two` + end("a") + `</text:p><text:p>three` + end("b") + `End</text:p>`,
	} {
		doc := odtWith(t, odtChanges([]string{"a", "b"}, body))
		if n, err := doc.RejectChanges(); n != 2 || err != nil {
			t.Fatal(name, n, err)
		}
		if got := text(t, doc); got != "Keep End" {
			t.Errorf("%s: text = %q", name, got)
		}
	}
}

func TestRejectingADeletionKeepsTheHeading(t *testing.T) {
	doc := odtWith(t, `<text:tracked-changes><text:changed-region text:id="a"><text:deletion>`+changeInfo+
		`<text:p> gone</text:p><text:p>also gone </text:p></text:deletion></text:changed-region></text:tracked-changes>`+
		`<text:h text:outline-level="1">Title<text:change text:change-id="a"/>rest</text:h>`)
	if n, err := doc.RejectChanges(); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	got := part(t, doc, "content.xml")
	if !strings.Contains(got, `<text:h text:outline-level="1">Title gone</text:h>`) {
		t.Errorf("heading lost: %s", got)
	}
	if got := text(t, doc); got != "Title gone\nalso gone rest" {
		t.Errorf("text = %q", got)
	}
}

func TestDeletedCommentsAreNotListedInOdt(t *testing.T) {
	doc := odtWith(t, `<text:tracked-changes><text:changed-region text:id="a"><text:deletion>`+changeInfo+
		`<text:p><office:annotation><text:p>gone</text:p></office:annotation>old</text:p></text:deletion></text:changed-region></text:tracked-changes>`+
		`<text:p>x<text:change text:change-id="a"/></text:p>`)
	if comments, err := doc.Comments(); len(comments) != 0 || err != nil {
		t.Error(comments, err)
	}
	if n, err := doc.RemoveComments(); n != 0 || err != nil {
		t.Error(n, err)
	}
}

// A value with line breaks must not erase what shares the w:t with the mark.
func TestValueWithBreaksKeepsItsNeighbours(t *testing.T) {
	doc := docxWith(t, `<w:p><w:r><w:t xml:space="preserve">before <!--c-->${v} and <!--d-->${w} after</w:t></w:r></w:p>`, `<w:p/>`)
	fill(t, doc, map[string]string{"v": "one\ntwo", "w": "three\tfour"})
	if got, want := text(t, doc), "\nbefore one\ntwo and three\tfour after"; got != want {
		t.Errorf("text = %q, want %q\n%s", got, want, part(t, doc, "word/document.xml"))
	}
	if got := part(t, doc, "word/document.xml"); !strings.Contains(got, "<!--c-->") || !strings.Contains(got, "<!--d-->") {
		t.Error(got)
	}
}

func TestSaveFileKeepsThePermissions(t *testing.T) {
	formats(t, func(t *testing.T, doc lauda.Editor, _ func() lauda.Editor) {
		dir := t.TempDir()
		mode := func(path string) fs.FileMode {
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			return info.Mode().Perm()
		}
		save := func(path string) {
			if err := doc.SaveFile(path); err != nil {
				t.Fatal(err)
			}
		}
		// A new file gets what any new file would get, following the umask.
		plain := filepath.Join(dir, "plain")
		file, err := os.Create(plain)
		if err != nil {
			t.Fatal(err)
		}
		file.Close()
		path := filepath.Join(dir, "doc")
		save(path)
		if got, want := mode(path), mode(plain); got != want {
			t.Errorf("new file: %v, want %v", got, want)
		}
		for _, want := range []fs.FileMode{0o600, 0o640} {
			os.Chmod(path, want)
			save(path)
			if got := mode(path); got != want {
				t.Errorf("existing file: %v, want %v", got, want)
			}
		}
		if left, _ := filepath.Glob(filepath.Join(dir, ".lauda-*")); len(left) != 0 {
			t.Error(left)
		}
		if err := doc.Save(io.Discard); err != nil {
			t.Fatal(err)
		}
	})
}

// A header relationship that points back to the body is not read twice.
func TestStoriesAreNotRepeated(t *testing.T) {
	doc, err := docx.OpenBytes(zipOf(t, map[string]string{
		"[Content_Types].xml":          `<Types><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`,
		"_rels/.rels":                  `<Relationships><Relationship Id="r1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`,
		"word/_rels/document.xml.rels": `<Relationships><Relationship Id="h1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/header" Target="document.xml"/></Relationships>`,
		"word/document.xml":            `<w:document ` + wordNS + `><w:body><w:p><w:r><w:t>once</w:t></w:r></w:p></w:body></w:document>`,
	}))
	if err != nil {
		t.Fatal(err)
	}
	if got := text(t, doc); got != "once" {
		t.Errorf("text = %q", got)
	}
}

// A long document of similar paragraphs compresses hundreds to one: the limit
// against zip bombs must not refuse what the library itself wrote.
func TestLongRepetitiveDocumentOpensAgain(t *testing.T) {
	formats(t, func(t *testing.T, doc lauda.Editor, reopen func() lauda.Editor) {
		body := template(t, doc)
		for range 40_000 {
			body.AddText("The same line, again and again.")
		}
		text, err := reopen().Text()
		if err != nil || strings.Count(text, "\n") != 39_999 {
			t.Errorf("%d line breaks, %v; want 39999", strings.Count(text, "\n"), err)
		}
	})
}
