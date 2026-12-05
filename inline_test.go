package lauda_test

import (
	"errors"
	"fmt"
	"image"
	"strings"
	"testing"

	"github.com/gtcesar/lauda"
)

func TestSetInline(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			body := template(t, doc)
			body.AddText("Result: ${verdict}, as ruled. Again ${verdict}!", lauda.TextStyle{Italic: true})
			body.AddTable().AddRow().AddCell(lauda.Cm(5)).AddText("${verdict}")

			calls := 0
			n, err := doc.SetInline("verdict", func(p lauda.Paragraph) {
				calls++
				p.AddText(fmt.Sprintf("no %d", calls), lauda.TextStyle{Bold: true, Color: "C00000"})
				// Content that looks like the mark itself is not filled again.
				p.AddText(" ${verdict}")
			})
			if err != nil || n != 3 || calls != 3 {
				t.Fatalf("n=%d calls=%d err=%v", n, calls, err)
			}
			want := "Result: no 1 ${verdict}, as ruled. Again no 2 ${verdict}! no 3 ${verdict}"
			if got := lines(t, doc); got != want {
				t.Errorf("text = %q", got)
			}
			saveAndOpen(t, doc)
		})
	}
}

func TestSetInlineRemovesTheMark(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			template(t, doc).AddText("a ${x} b ${y}")
			if n, err := doc.SetInline("x", nil); err != nil || n != 1 {
				t.Fatal(n, err)
			}
			if n, err := doc.SetInline("${y}", func(lauda.Paragraph) {}); err != nil || n != 1 {
				t.Fatal(n, err)
			}
			if n, err := doc.SetInline("absent", nil); err != nil || n != 0 {
				t.Fatal(n, err)
			}
			if got := lines(t, doc); got != "a b" {
				t.Errorf("text = %q", got)
			}
			saveAndOpen(t, doc)
		})
	}
}

func TestSetInlineEverythingAParagraphTakes(t *testing.T) {
	picture := pngBytes(t, image.NewRGBA(image.Rect(0, 0, 4, 4)))
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			template(t, doc).AddText("before ${x} after", lauda.TextStyle{Font: "Arial", Size: 14})
			_, err := doc.SetInline("x", func(p lauda.Paragraph) {
				p.AddText("one\ntwo ")
				p.AddLink("https://example.com", "site")
				p.AddImage(picture)
				p.AddPageNumber()
				p.AddBookmark("here")
				p.AddFootnote().AddText("a note")
				p.AddComment("Ana").AddText("a comment")
			})
			if err != nil {
				t.Fatal(err)
			}
			if got := lines(t, doc); !strings.Contains(got, "before one two site") || !strings.Contains(got, "a note") {
				t.Errorf("text = %q", got)
			}
			if comments, err := doc.Comments(); err != nil || len(comments) != 1 || comments[0].Text != "a comment" {
				t.Errorf("comments = %v %v", comments, err)
			}
			saveAndOpen(t, doc)
		})
	}
}

// A link cannot go inside a link: nothing of what was built stays.
func TestSetInlineRefused(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			body := template(t, doc)
			body.AddText("first ${x}")
			body.AddParagraph().AddLink("https://example.com", "see ${x}")
			before := mainXML(t, doc)

			n, err := doc.SetInline("x", func(p lauda.Paragraph) {
				p.AddBookmark(fmt.Sprintf("b%d", len(lines(t, doc))))
				p.AddFootnote().AddText("orphan")
				p.AddComment("Ana").AddText("dropped")
				p.AddLink("https://example.org", "other")
			})
			if n != 0 || !errors.Is(err, lauda.ErrUnsupported) {
				t.Fatalf("n=%d err=%v", n, err)
			}
			if got := lines(t, doc); got != "first ${x} see ${x}" {
				t.Errorf("text = %q", got)
			}
			if comments, _ := doc.Comments(); len(comments) != 0 {
				t.Errorf("comments = %v", comments)
			}
			if after := mainXML(t, doc); strings.Contains(after, "orphan") || strings.Contains(after, "smartTag") || len(after) < len(before) {
				t.Errorf("content changed:\n%s", after)
			}
			// The document can still be filled and saved.
			if n, err := doc.SetInline("x", func(p lauda.Paragraph) { p.AddText("ok") }); err != nil || n != 2 {
				t.Fatal(n, err)
			}
			saveAndOpen(t, doc)
		})
	}
}

func TestSetInlinePanicLeavesNothing(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			template(t, doc).AddText("a ${x} b")
			func() {
				defer func() { recover() }()
				doc.SetInline("x", func(p lauda.Paragraph) {
					p.AddText("half")
					panic("boom")
				})
			}()
			if got := lines(t, doc); got != "a ${x} b" {
				t.Errorf("text = %q", got)
			}
			saveAndOpen(t, doc)
		})
	}
}

func TestSetInlineInACopy(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			body := template(t, doc)
			body.AddTable().AddRow().AddCell(lauda.Cm(5)).AddText("${item}: ${state}")
			body.AddText("${state}")
			_, err := doc.RepeatRow("item", 2, func(i int, row lauda.Fragment) error {
				if _, err := row.SetValue("item", fmt.Sprint(i+1)); err != nil {
					return err
				}
				n, err := row.SetInline("state", func(p lauda.Paragraph) { p.AddText("ok", lauda.TextStyle{Bold: true}) })
				if n != 1 {
					t.Errorf("n = %d", n)
				}
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
			if got := lines(t, doc); got != "1: ok 2: ok ${state}" {
				t.Errorf("text = %q", got)
			}
			saveAndOpen(t, doc)
		})
	}
}

// The mark is split into runs, as editors do, and the run holds more than it.
func TestSetInlineSplitsTheRun(t *testing.T) {
	doc := docxWith(t, `<w:p><w:r><w:rPr><w:b/><w:color w:val="00FF00"/><w:sz w:val="40"/></w:rPr>`+
		`<w:t xml:space="preserve">A ${na</w:t></w:r><w:r><w:t>me} Z</w:t><w:tab/><w:t>end</w:t></w:r></w:p>`, "")
	if _, err := doc.SetInline("name", func(p lauda.Paragraph) {
		p.AddText("new", lauda.TextStyle{Italic: true, Color: "FF0000"})
		p.AddLink("https://example.com", "link")
	}); err != nil {
		t.Fatal(err)
	}
	got := mainXML(t, doc)
	// Own formatting over the formatting of the mark, in the order of the schema.
	for _, want := range []string{
		`<w:rPr><w:b/><w:i/><w:iCs/><w:color w:val="FF0000"/><w:sz w:val="40"/></w:rPr><w:t>new</w:t>`,
		// The style of the link shows: the colour of the mark is not copied.
		`<w:rPr><w:rStyle w:val="Hyperlink"/><w:b/><w:sz w:val="40"/></w:rPr><w:t>link</w:t>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in\n%s", want, got)
		}
	}
	if text := text(t, doc); text != "A newlink Z\tend" {
		t.Errorf("text = %q", text)
	}
}

// A control of plain text takes text but not links.
func TestSetInlineInAPlainTextControl(t *testing.T) {
	doc := docxWith(t, `<w:p><w:sdt><w:sdtPr><w:text/></w:sdtPr><w:sdtContent><w:r><w:t>${x}</w:t></w:r></w:sdtContent></w:sdt></w:p>`, "")
	_, err := doc.SetInline("x", func(p lauda.Paragraph) { p.AddLink("https://example.com", "no") })
	if !errors.Is(err, lauda.ErrUnsupported) {
		t.Fatal(err)
	}
	if n, err := doc.SetInline("x", func(p lauda.Paragraph) { p.AddText("yes") }); err != nil || n != 1 {
		t.Fatal(n, err)
	}
}

// A mark in a header, with the formatting of its span or run.
func TestSetInlineInAHeader(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			section, err := doc.Section()
			if err != nil {
				t.Fatal(err)
			}
			header, err := section.Header()
			if err != nil {
				t.Fatal(err)
			}
			header.AddText("No. ${n}")
			if n, err := doc.SetInline("n", func(p lauda.Paragraph) { p.AddText("7").AddPageCount() }); err != nil || n != 1 {
				t.Fatal(n, err)
			}
			if got := lines(t, doc); got != "No. 71" {
				t.Errorf("text = %q", got)
			}
			saveAndOpen(t, doc)
		})
	}
}
