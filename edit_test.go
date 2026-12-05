package lauda_test

import (
	"errors"
	"image"
	"strings"
	"testing"

	"github.com/gtcesar/lauda"
)

// paragraphOf finds the paragraph that reads as text.
func paragraphOf(t *testing.T, container lauda.Container, text string) lauda.Paragraph {
	t.Helper()
	for _, block := range container.Blocks() {
		if p, ok := block.(lauda.Paragraph); ok && p.Text() == text {
			return p
		}
	}
	t.Fatalf("no paragraph %q in:\n%s", text, outline(container.Blocks()))
	return nil
}

func tableIn(t *testing.T, container lauda.Container) lauda.Table {
	t.Helper()
	for _, block := range container.Blocks() {
		if found, ok := block.(lauda.Table); ok {
			return found
		}
	}
	t.Fatal("no table")
	return nil
}

func read(t *testing.T, doc lauda.Editor) string {
	t.Helper()
	return strings.Trim(outline(template(t, doc).Blocks()), "\n")
}

func after(t *testing.T, block lauda.Block) lauda.Container {
	t.Helper()
	c, err := block.After()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func before(t *testing.T, block lauda.Block) lauda.Container {
	t.Helper()
	c, err := block.Before()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func remove(t *testing.T, blocks ...lauda.Block) {
	t.Helper()
	for _, block := range blocks {
		if err := block.Remove(); err != nil {
			t.Fatal(err)
		}
	}
}

func oneCell(c lauda.Container, text string) {
	c.AddTable(lauda.TableStyle{Borders: true}).AddRow().AddCell(lauda.Cm(4)).AddText(text)
}

func TestRemove(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			body := template(t, doc)
			body.AddText("one")
			body.AddHeading(1, "two")
			oneCell(body, "first table")
			body.AddText("between")
			oneCell(body, "second table")
			list := body.AddList(lauda.ListStyle{Kind: lauda.Numbers})
			list.AddItem().AddText("item a")
			list.AddItem().AddText("item b")
			body.AddText("last").AddBookmark("here")
			doc = reopen(t, doc)
			body = template(t, doc)

			two := paragraphOf(t, body, "two")
			remove(t, two, paragraphOf(t, body, "item a"), paragraphOf(t, body, "item b"),
				paragraphOf(t, body, "last"))
			// The paragraph between two tables is emptied, not lost, in Word.
			remove(t, paragraphOf(t, body, "between"))

			if err := two.Remove(); !errors.Is(err, lauda.ErrInvalidReference) {
				t.Errorf("removing twice: %v", err)
			}
			if _, err := two.After(); !errors.Is(err, lauda.ErrInvalidReference) {
				t.Errorf("after a removed block: %v", err)
			}
			if _, err := two.Replace("t", "x"); !errors.Is(err, lauda.ErrInvalidReference) {
				t.Errorf("replacing in a removed block: %v", err)
			}

			doc = reopen(t, doc)
			want := "one\n|first table|\n|second table|"
			if doc.Format() == lauda.DOCX {
				want = "one\n|first table|\n\n|second table|"
			}
			if got := read(t, doc); got != want {
				t.Errorf("blocks:\n%q\nwant:\n%q", got, want)
			}

			remove(t, tableIn(t, template(t, doc)))
			remove(t, tableIn(t, template(t, doc)))
			doc = reopen(t, doc)
			if got := strings.ReplaceAll(read(t, doc), "\n", ""); got != "one" {
				t.Errorf("without tables: %q", got)
			}
		})
	}
}

// What is added to removed content would be lost, so Save says so.
func TestAddingToWhatWasRemoved(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			body := template(t, doc)
			p := body.AddText("gone")
			remove(t, p)
			p.AddText("lost")
			if err := doc.Save(discard{}); !errors.Is(err, lauda.ErrInvalidReference) {
				t.Errorf("Save = %v", err)
			}
		})
	}
}

type discard struct{}

func (discard) Write(b []byte) (int, error) { return len(b), nil }

func TestRemoveRefuses(t *testing.T) {
	picture := pngBytes(t, image.NewRGBA(image.Rect(0, 0, 4, 4)))
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			body := template(t, doc)
			body.AddText("picture ").AddImage(picture)
			body.AddText("note").AddFootnote().AddText("below")
			body.AddText("comment").AddComment("Ana").AddText("check")
			oneCell(body, "x")
			tableIn(t, body).Rows()[0].Cells()[0].AddImage(picture)
			doc = reopen(t, doc)
			was := mainXML(t, doc)
			for _, block := range template(t, doc).Blocks() {
				if p, ok := block.(lauda.Paragraph); ok && p.Text() == "" {
					continue
				}
				if err := block.Remove(); !errors.Is(err, lauda.ErrUnsupported) {
					t.Errorf("Remove = %v", err)
				}
				if p, ok := block.(lauda.Paragraph); ok {
					if err := p.SetText("new"); !errors.Is(err, lauda.ErrUnsupported) {
						t.Errorf("SetText = %v", err)
					}
				}
			}
			if mainXML(t, doc) != was {
				t.Error("a refusal changed the content")
			}
		})
	}
}

func TestBeforeAndAfter(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			body := template(t, doc)
			body.AddText("one")
			body.AddText("two")
			doc = reopen(t, doc)
			body = template(t, doc)

			one := paragraphOf(t, body, "one")
			start := before(t, one)
			start.AddText("a")
			start.AddText("b")
			middle := after(t, one)
			middle.AddHeading(2, "title")
			list := middle.AddList()
			list.AddItem().AddText("x")
			list.AddItem().AddText("y")
			oneCell(middle, "t1")
			oneCell(middle, "t2")
			middle.AddText("end of middle")
			if got := middle.Blocks(); len(got) != 0 {
				t.Errorf("an insertion point lists %d blocks", len(got))
			}
			end := after(t, paragraphOf(t, body, "two"))
			oneCell(end, "t3")
			end.AddText("c")

			doc = reopen(t, doc)
			between := "\n"
			if doc.Format() == lauda.DOCX {
				between = "\n\n" // Word needs a paragraph between tables
			}
			want := "a\nb\none\nh2:title\nx\ny\n|t1|" + between + "|t2|\nend of middle\ntwo\n|t3|\nc"
			if got := read(t, doc); got != want {
				t.Errorf("blocks:\n%q\nwant:\n%q", got, want)
			}

			// Beside tables, and inside a cell.
			table := tableIn(t, template(t, doc))
			oneCell(before(t, table), "t0")
			cell := table.Rows()[0].Cells()[0]
			oneCell(after(t, paragraphOf(t, cell, "t1")), "inner")
			doc = reopen(t, doc)
			got := read(t, doc)
			for _, part := range []string{"y\n|t0|" + between, "|t1/|inner|"} {
				if !strings.Contains(got, part) {
					t.Errorf("missing %q in:\n%q", part, got)
				}
			}
		})
	}
}

// The anchor of a container may be removed after the container was made.
func TestAfterRemovedAnchor(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			p := template(t, doc).AddText("one")
			c := after(t, p)
			remove(t, p)
			c.AddText("nowhere")
			if err := doc.Save(discard{}); !errors.Is(err, lauda.ErrInvalidReference) {
				t.Errorf("Save = %v", err)
			}
		})
	}
}

func TestReplace(t *testing.T) {
	bold := lauda.TextStyle{Bold: true}
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			body := template(t, doc)
			p := body.AddParagraph()
			p.AddText("The old cont").AddText("ract, the old one", bold).AddText("\nold").AddText("er")
			doc = reopen(t, doc)
			p = template(t, doc).Blocks()[0].(lauda.Paragraph)
			for _, c := range []struct {
				old, new string
				count    int
			}{
				{"contract", "agreement", 1}, // split between two runs
				{"old", "new", 3},
				{"one\nnew", "x", 0}, // does not cross a line break
				{"absent", "x", 0},
			} {
				n, err := p.Replace(c.old, c.new)
				if err != nil || n != c.count {
					t.Errorf("Replace(%q) = %d, %v; want %d", c.old, n, err, c.count)
				}
			}
			if _, err := p.Replace("", "x"); !errors.Is(err, lauda.ErrInvalidReference) {
				t.Errorf("empty search: %v", err)
			}
			doc = reopen(t, doc)
			if got, want := read(t, doc), "The new agreement, the new one\nnewer"; got != want {
				t.Errorf("text = %q, want %q", got, want)
			}
		})
	}
}

func TestSetText(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			body := template(t, doc)
			body.AddHeading(1, "Annex").AddBookmark("annex")
			body.AddParagraph().AddText("old", lauda.TextStyle{Color: "C00000"}).AddText(" text")
			body.AddText("to be empty")
			body.AddText("go").AddLink("#annex", "to the annex")
			doc = reopen(t, doc)
			body = template(t, doc)

			set := func(old, new string, style ...lauda.TextStyle) {
				if err := paragraphOf(t, body, old).SetText(new, style...); err != nil {
					t.Fatal(err)
				}
			}
			set("Annex", "Appendix")
			set("old text", "red\tand bold", lauda.TextStyle{Bold: true})
			set("to be empty", "")
			set("goto the annex", " plain ")
			if err := paragraphOf(t, body, "Appendix").SetText("x", lauda.TextStyle{Style: "none"}); !errors.Is(err, lauda.ErrUnknownStyle) {
				t.Errorf("unknown style: %v", err)
			}

			doc = reopen(t, doc)
			if got, want := read(t, doc), "h1:Appendix\nred\tand bold\n\n plain "; got != want {
				t.Errorf("text = %q, want %q", got, want)
			}
			// The bookmark stays and the new text looks like the old.
			xml := mainXML(t, doc)
			kept := []string{`w:name="annex"`, `w:val="C00000"`}
			if doc.Format() == lauda.ODT {
				kept = []string{`text:name="annex"`, `text:style-name="LT`}
			}
			for _, part := range kept {
				if !strings.Contains(xml, part) {
					t.Errorf("missing %s in %s", part, xml)
				}
			}
			if strings.Contains(xml, "hyperlink") || strings.Contains(xml, "<text:a ") {
				t.Error("the old link stayed")
			}
		})
	}
}

func TestSetStyle(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			body := template(t, doc)
			body.AddHeading(2, "Two")
			body.AddText("body")
			body.AddParagraph(lauda.ParagraphStyle{Align: lauda.AlignCenter, SpaceBefore: lauda.Pt(10)}).AddText("centred")
			doc = reopen(t, doc)
			body = template(t, doc)
			heading := paragraphOf(t, body, "Two")
			headingStyle := heading.Style()

			set := func(p lauda.Paragraph, style lauda.ParagraphStyle) {
				if err := p.SetStyle(style); err != nil {
					t.Fatal(err)
				}
			}
			text := paragraphOf(t, body, "body")
			set(text, lauda.ParagraphStyle{Style: headingStyle, Align: lauda.AlignRight})
			set(paragraphOf(t, body, "centred"), lauda.ParagraphStyle{SpaceAfter: lauda.Pt(20), IndentLeft: lauda.Cm(1)})
			set(heading, lauda.ParagraphStyle{})
			if err := heading.SetStyle(lauda.ParagraphStyle{Style: "none"}); !errors.Is(err, lauda.ErrUnknownStyle) {
				t.Errorf("unknown style: %v", err)
			}
			// The same Paragraph still points at the content.
			if text.HeadingLevel() != 2 || text.Style() != headingStyle {
				t.Errorf("level %d, style %q", text.HeadingLevel(), text.Style())
			}

			doc = reopen(t, doc)
			if got, want := read(t, doc), "h2:Two\nh2:body\ncentred"; got != want {
				t.Errorf("blocks = %q, want %q", got, want)
			}
			xml := mainXML(t, doc)
			kept := []string{`w:jc w:val="center"`, `w:before="200"`, `w:after="400"`, `w:left="567"`}
			if doc.Format() == lauda.ODT {
				kept = []string{`fo:text-align="center"`, `fo:margin-top="0.3528cm"`, `fo:margin-bottom="0.7056cm"`, `fo:margin-left="1cm"`}
			}
			for _, part := range kept {
				if !strings.Contains(xml, part) {
					t.Errorf("missing %s in %s", part, xml)
				}
			}
		})
	}
}

// Removing the only content of a wrapper or of a list takes what held it.
func TestRemoveTakesEmptyHolders(t *testing.T) {
	t.Run("docx", func(t *testing.T) {
		doc := docxWith(t, `<w:p><w:r><w:t>a</w:t></w:r></w:p>`+
			`<w:sdt><w:sdtPr/><w:sdtContent><w:p><w:r><w:t>controlled</w:t></w:r></w:p></w:sdtContent></w:sdt>`+
			`<w:tbl><w:tr><w:tc><w:p><w:r><w:t>only</w:t></w:r></w:p></w:tc></w:tr></w:tbl>`+
			`<w:p><w:pPr><w:pageBreakBefore/></w:pPr><w:r><w:t>next page</w:t></w:r></w:p>`+
			`<w:p><w:pPr><w:sectPr/></w:pPr><w:r><w:t>last of section</w:t></w:r></w:p>`+
			`<w:p><w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:t>half</w:t></w:r></w:p>`+
			`<w:p><w:r><w:fldChar w:fldCharType="end"/></w:r></w:p>`+
			`<w:p><w:bookmarkStart w:id="1" w:name="x"/><w:r><w:t>half mark</w:t></w:r></w:p>`+
			`<w:p><w:bookmarkEnd w:id="1"/></w:p>`, `<w:p><w:r><w:t>head</w:t></w:r></w:p>`)
		body := template(t, doc)
		for _, text := range []string{"last of section", "half", "half mark"} {
			if err := paragraphOf(t, body, text).Remove(); !errors.Is(err, lauda.ErrUnsupported) {
				t.Errorf("%q: %v", text, err)
			}
		}
		// The end of a section stays when only the text changes.
		if err := paragraphOf(t, body, "last of section").SetText("changed"); err != nil {
			t.Fatal(err)
		}
		remove(t, paragraphOf(t, body, "controlled"), paragraphOf(t, body, "next page"))
		remove(t, paragraphOf(t, tableIn(t, body).Rows()[0].Cells()[0], "only"))
		section, err := doc.Section()
		if err != nil {
			t.Fatal(err)
		}
		header, err := section.Header()
		if err != nil {
			t.Fatal(err)
		}
		if blocks := header.Blocks(); len(blocks) > 0 {
			remove(t, blocks...)
		}
		xml := mainXML(t, doc)
		for _, part := range []string{"w:sdt", "controlled", "next page"} {
			if strings.Contains(xml, part) {
				t.Errorf("%s stayed in %s", part, xml)
			}
		}
		for _, part := range []string{`<w:tc><w:p/></w:tc>`, `<w:pageBreakBefore/>`, "<w:sectPr/></w:pPr><w:r><w:t>changed"} {
			if !strings.Contains(xml, part) {
				t.Errorf("missing %s in %s", part, xml)
			}
		}
	})
	t.Run("odt", func(t *testing.T) {
		doc := odtWith(t, `<text:list xml:id="one"><text:list-item><text:p>a</text:p></text:list-item></text:list>`+
			`<text:list xml:id="two" text:continue-list="one"><text:list-item><text:p>b</text:p></text:list-item></text:list>`+
			`<text:list text:continue-list="two"><text:list-item><text:p>c</text:p></text:list-item><text:list-item><text:p>d</text:p></text:list-item></text:list>`+
			`<text:numbered-paragraph><text:p>numbered</text:p></text:numbered-paragraph>`)
		body := template(t, doc)
		oneCell(after(t, paragraphOf(t, body, "numbered")), "beside")
		remove(t, paragraphOf(t, body, "b"), paragraphOf(t, body, "d"))
		xml := mainXML(t, doc)
		if strings.Contains(xml, `xml:id="two"`) || !strings.Contains(xml, `<text:list text:continue-list="one">`) {
			t.Errorf("lists: %s", xml)
		}
		if !strings.Contains(xml, "</text:numbered-paragraph><table:table") {
			t.Errorf("table inside the numbered paragraph: %s", xml)
		}
		remove(t, paragraphOf(t, body, "numbered"))
		if strings.Contains(mainXML(t, doc), "numbered-paragraph") {
			t.Error("empty numbered paragraph stayed")
		}
		inside := after(t, paragraphOf(t, body, "a"))
		inside.AddText("inside the item")
		inside.AddList().AddItem().AddText("nested")
		if err := doc.Save(discard{}); err != nil {
			t.Errorf("paragraph and list in a list item: %v", err)
		}
		oneCell(after(t, paragraphOf(t, body, "a")), "no")
		if err := doc.Save(discard{}); !errors.Is(err, lauda.ErrUnsupported) {
			t.Errorf("table in a list item: %v", err)
		}
	})
}

func TestEditingOpenDocumentBreaks(t *testing.T) {
	doc := blankEditors(t)["odt"]
	body := template(t, doc)
	body.AddText("a")
	body.AddText("b", lauda.TextStyle{})
	body.AddParagraph(lauda.ParagraphStyle{PageBreakBefore: true}).AddText("new page")
	if _, err := doc.AddSection(); err != nil {
		t.Fatal(err)
	}
	body.AddText("second section")
	doc = reopen(t, doc)
	body = template(t, doc)
	if err := paragraphOf(t, body, "second section").Remove(); !errors.Is(err, lauda.ErrUnsupported) {
		t.Errorf("start of a section: %v", err)
	}
	page := paragraphOf(t, body, "new page")
	remove(t, page)
	if got := read(t, doc); got != "a\nb\n\nsecond section" {
		t.Errorf("blocks = %q", got)
	}
}

func TestEditingNeedsABlock(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			template(t, doc).AddText("a ${x} b")
			if _, err := doc.SetInline("x", func(p lauda.Paragraph) {
				if err := p.Remove(); !errors.Is(err, lauda.ErrInvalidReference) {
					t.Errorf("Remove = %v", err)
				}
				if _, err := p.After(); !errors.Is(err, lauda.ErrInvalidReference) {
					t.Errorf("After = %v", err)
				}
				p.AddText("y")
			}); err != nil {
				t.Fatal(err)
			}
			if got := read(t, doc); got != "a y b" {
				t.Errorf("text = %q", got)
			}
		})
	}
}

// A list whose items were removed starts again.
func TestListAfterRemoving(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			list := template(t, doc).AddList()
			remove(t, list.AddItem())
			list.AddItem().AddText("again")
			doc = reopen(t, doc)
			if got := read(t, doc); got != "again" {
				t.Errorf("blocks = %q", got)
			}
		})
	}
}

// The empty paragraph of a cell may have been written in before the cell gets
// its first block.
func TestCellKeepsItsParagraph(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			template(t, doc).AddTable().AddRow().AddCell(lauda.Cm(3))
			doc = reopen(t, doc)
			cell := tableIn(t, template(t, doc)).Rows()[0].Cells()[0]
			cell.Blocks()[0].(lauda.Paragraph).AddText("first")
			cell.AddText("second")
			if got := read(t, doc); got != "|first/second|" {
				t.Errorf("cell = %q", got)
			}
		})
	}
}
