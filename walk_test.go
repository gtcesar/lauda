package lauda_test

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/docx"
	"github.com/gtcesar/lauda/odt"
)

// outline writes what Blocks finds, one line for each, tables indented.
func outline(blocks []lauda.Block) string {
	var out []string
	for _, block := range blocks {
		switch b := block.(type) {
		case lauda.Paragraph:
			line := b.Text()
			if level := b.HeadingLevel(); level > 0 {
				line = fmt.Sprintf("h%d:%s", level, line)
			}
			out = append(out, line)
		case lauda.Table:
			for _, row := range b.Rows() {
				var cells []string
				for _, cell := range row.Cells() {
					cells = append(cells, strings.ReplaceAll(outline(cell.Blocks()), "\n", "/"))
				}
				out = append(out, "|"+strings.Join(cells, "|")+"|")
			}
		}
	}
	return strings.Join(out, "\n")
}

func reopen(t *testing.T, doc lauda.Editor) lauda.Editor {
	t.Helper()
	var saved bytes.Buffer
	if err := doc.Save(&saved); err != nil {
		t.Fatal(err)
	}
	var opened lauda.Editor
	var err error
	if doc.Format() == lauda.DOCX {
		opened, err = docx.OpenBytes(saved.Bytes())
	} else {
		opened, err = odt.OpenBytes(saved.Bytes())
	}
	if err != nil {
		t.Fatal(err)
	}
	return opened
}

func TestBlocks(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			body := template(t, doc)
			body.AddTOC(lauda.TOCStyle{Title: "Contents"})
			body.AddHeading(1, "One")
			body.AddText("first")
			list := body.AddList()
			list.AddItem().AddText("item")
			list.AddItem(1).AddText("inner item")
			table := body.AddTable()
			row := table.AddRow()
			row.AddCell(lauda.Cm(3), lauda.CellStyle{RowSpan: 2}).AddText("tall")
			row.AddCell(lauda.Cm(3)).AddText("a")
			table.AddRow().AddCell(lauda.Cm(3)).AddText("b")
			table.AddRow().AddCell(lauda.Cm(6), lauda.CellStyle{ColSpan: 2}).AddText("wide")
			body.AddHeading(2, "Two")
			section, err := doc.Section()
			if err != nil {
				t.Fatal(err)
			}
			header, err := section.Header()
			if err != nil {
				t.Fatal(err)
			}
			header.AddText("top")

			doc = reopen(t, doc)
			body = template(t, doc)
			got := outline(body.Blocks())
			// The entries of the contents are left out; its title stays.
			want := "Contents\nh1:One\nfirst\nitem\ninner item\n|tall|a|\n|b|\n|wide|\nh2:Two"
			if got = strings.Trim(got, "\n"); got != want {
				t.Errorf("blocks:\n%s\nwant:\n%s", got, want)
			}
			if section, err = doc.Section(); err != nil {
				t.Fatal(err)
			}
			if header, err = section.Header(); err != nil {
				t.Fatal(err)
			}
			if got := outline(header.Blocks()); got != "top" {
				t.Errorf("header = %q", got)
			}

			// Walking changes nothing.
			before := mainXML(t, doc)
			outline(template(t, doc).Blocks())
			if after := mainXML(t, doc); after != before {
				t.Error("walking changed the content")
			}
		})
	}
}

// What Blocks returns takes the same calls as what Add returns.
func TestBlocksCanBeAddedTo(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			body := template(t, doc)
			body.AddText("one")
			table := body.AddTable()
			row := table.AddRow()
			row.AddCell(lauda.Cm(3))
			row.AddCell(lauda.Cm(3)).AddText("x")
			doc = reopen(t, doc)

			for _, block := range template(t, doc).Blocks() {
				switch b := block.(type) {
				case lauda.Paragraph:
					if b.Text() == "one" {
						b.AddText(" more", lauda.TextStyle{Bold: true})
					}
				case lauda.Table:
					cells := b.Rows()[0].Cells()
					cells[0].AddText("filled") // takes the place of the empty paragraph
					cells[1].AddText("y")
				}
			}
			doc = reopen(t, doc)
			got := strings.Trim(outline(template(t, doc).Blocks()), "\n")
			if got != "one more\n|filled|x/y|" {
				t.Errorf("blocks = %q", got)
			}
		})
	}
}

// A row of a table of the document comes with its cells and takes no others.
func TestBlocksRefuseNewRows(t *testing.T) {
	for _, add := range []func(lauda.Table){
		func(table lauda.Table) { table.AddRow().AddCell(lauda.Cm(3)).AddText("no") },
		func(table lauda.Table) { table.Rows()[0].AddCell(lauda.Cm(3)).AddText("no") },
	} {
		for name, doc := range blankEditors(t) {
			template(t, doc).AddTable().AddRow().AddCell(lauda.Cm(3)).AddText("x")
			doc = reopen(t, doc)
			body := template(t, doc)
			for _, block := range body.Blocks() {
				if table, ok := block.(lauda.Table); ok {
					add(table)
				}
			}
			if err := doc.Err(); !errors.Is(err, lauda.ErrUnsupported) {
				t.Errorf("%s: %v", name, err)
			}
			if got := outline(body.Blocks()); !strings.Contains(got, "|x|") || strings.Contains(got, "no") {
				t.Errorf("%s: %q", name, got)
			}
		}
	}
}

func TestStyleName(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			if err := doc.DefineStyle(lauda.NamedStyle{Name: "Remark"}); err != nil {
				t.Fatal(err)
			}
			body := template(t, doc)
			body.AddParagraph(lauda.ParagraphStyle{Style: "Remark"}).AddText("a")
			body.AddParagraph(lauda.ParagraphStyle{Style: "Remark", Align: lauda.AlignCenter}).AddText("b")
			body.AddText("c")
			var got []string
			for _, block := range template(t, reopen(t, doc)).Blocks() {
				if p, ok := block.(lauda.Paragraph); ok && p.Text() != "" {
					got = append(got, p.Style())
				}
			}
			if strings.Join(got, ",") != "Remark,Remark," {
				t.Errorf("styles = %q", got)
			}
		})
	}
}

// Wrappers are looked into; what a tracked change deleted is left out.
func TestBlocksInWrappers(t *testing.T) {
	word := docxWith(t, `<w:sdt><w:sdtContent><w:p><w:r><w:t>in control</w:t></w:r></w:p></w:sdtContent></w:sdt>`+
		`<w:del><w:p><w:r><w:delText>gone</w:delText></w:r></w:p></w:del>`+
		`<w:p><w:pPr><w:rPr><w:del w:id="1"/></w:rPr></w:pPr><w:del w:id="2"><w:r><w:delText>gone</w:delText></w:r></w:del></w:p>`+
		`<w:tbl><w:tr><w:trPr><w:del w:id="3"/></w:trPr><w:tc><w:p/></w:tc></w:tr>`+
		`<w:sdt><w:sdtContent><w:tr><w:tc><w:p><w:r><w:t>kept</w:t></w:r></w:p></w:tc></w:tr></w:sdtContent></w:sdt></w:tbl>`+
		// A contents written by hand: entries in a field, then ordinary text.
		`<w:p><w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText> TOC \h </w:instrText></w:r>`+
		`<w:r><w:fldChar w:fldCharType="separate"/></w:r><w:r><w:t>entry 1</w:t></w:r></w:p>`+
		`<w:p><w:r><w:t>entry 2</w:t></w:r></w:p>`+
		`<w:p><w:r><w:fldChar w:fldCharType="end"/></w:r></w:p>`+
		`<w:p><w:r><w:t>after</w:t></w:r></w:p>`, "")
	body, err := word.Body()
	if err != nil {
		t.Fatal(err)
	}
	if got := outline(body.Blocks()); got != "in control\n|kept|\nafter" {
		t.Errorf("docx = %q", got)
	}

	open := odtWith(t, `<text:tracked-changes><text:changed-region><text:deletion><text:p>gone</text:p></text:deletion>`+
		`</text:changed-region></text:tracked-changes><text:section><text:p>in section</text:p></text:section>`+
		`<text:list><text:list-header><text:p>head</text:p></text:list-header><text:list-item><text:p>item</text:p></text:list-item></text:list>`+
		`<text:alphabetical-index><text:index-body><text:index-title><text:p>Index</text:p></text:index-title>`+
		`<text:p>entry</text:p></text:index-body></text:alphabetical-index>`)
	blocks, err := open.Body()
	if err != nil {
		t.Fatal(err)
	}
	if got := outline(blocks.Blocks()); got != "in section\nhead\nitem\nIndex" {
		t.Errorf("odt = %q", got)
	}
}

func TestSetBlockListsNothing(t *testing.T) {
	for name, doc := range blankEditors(t) {
		template(t, doc).AddText("${x}")
		if _, err := doc.SetBlock("x", func(c lauda.Container) {
			if got := c.Blocks(); got != nil {
				t.Errorf("%s: %d blocks", name, len(got))
			}
		}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestProperties(t *testing.T) {
	created := time.Date(2026, 12, 5, 10, 30, 0, 0, time.UTC)
	want := lauda.Properties{Title: "Report <1>", Subject: "Hoists", Author: "Ana", Keywords: "lifting, test",
		Description: "Line one\nLine two", Created: created, Modified: created.Add(time.Hour)}
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			if err := doc.SetProperties(want); err != nil {
				t.Fatal(err)
			}
			doc = reopen(t, doc)
			got, err := doc.Properties()
			if err != nil {
				t.Fatal(err)
			}
			if !got.Created.Equal(want.Created) || !got.Modified.Equal(want.Modified) {
				t.Errorf("dates = %v %v", got.Created, got.Modified)
			}
			got.Created, got.Modified = want.Created, want.Modified
			if got != want {
				t.Errorf("properties = %+v", got)
			}
			// An empty field keeps what there is.
			if err := doc.SetProperties(lauda.Properties{Title: "New"}); err != nil {
				t.Fatal(err)
			}
			if got, err = reopen(t, doc).Properties(); err != nil || got.Title != "New" || got.Author != "Ana" {
				t.Errorf("properties = %+v %v", got, err)
			}
		})
	}
}

// Documents saved by another program, which has no properties filled.
func TestWalkSavedByAnotherProgram(t *testing.T) {
	for _, path := range []string{"testdata/libreoffice.docx", "testdata/libreoffice.odt",
		"testdata/minimal.docx", "testdata/minimal.odt", "testdata/template.docx", "testdata/changes.docx"} {
		t.Run(path, func(t *testing.T) {
			opened, err := openAs(path)
			if err != nil {
				t.Fatal(err)
			}
			doc := opened.(lauda.Editor)
			body, err := doc.Body()
			if err != nil {
				t.Fatal(err)
			}
			t.Log("\n" + outline(body.Blocks()))
			if err := doc.SetProperties(lauda.Properties{Title: "Walked", Keywords: "a,b"}); err != nil {
				t.Fatal(err)
			}
			got, err := reopen(t, doc).Properties()
			if err != nil || got.Title != "Walked" {
				t.Errorf("properties = %+v %v", got, err)
			}
		})
	}
}

// visit reads everything the walking methods offer.
func visit(blocks []lauda.Block) {
	for _, block := range blocks {
		switch b := block.(type) {
		case lauda.Paragraph:
			b.Text()
			b.Style()
			b.HeadingLevel()
		case lauda.Table:
			for _, row := range b.Rows() {
				for _, cell := range row.Cells() {
					visit(cell.Blocks())
				}
			}
		}
	}
}

// Reading a document, and saving it, leaves every part as it was.
func TestWalkingKeepsEveryByte(t *testing.T) {
	for _, path := range []string{"testdata/libreoffice.docx", "testdata/libreoffice.odt",
		"testdata/changes.docx", "testdata/changes.odt", "testdata/template.odt"} {
		original, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		opened, err := openAs(path)
		if err != nil {
			t.Fatal(err)
		}
		doc := opened.(lauda.Editor)
		body, err := doc.Body()
		if err != nil {
			t.Fatal(err)
		}
		visit(body.Blocks())
		if _, err := doc.Properties(); err != nil {
			t.Fatal(err)
		}
		var saved bytes.Buffer
		if err := doc.Save(&saved); err != nil {
			t.Fatal(err)
		}
		if !maps.Equal(contents(t, original), contents(t, saved.Bytes())) {
			t.Errorf("%s: walking changed a part", path)
		}
	}
}

// A link that cannot go in a paragraph of the document is not lost in silence.
func TestLinkInAPlainTextControlIsReported(t *testing.T) {
	doc := docxWith(t, `<w:sdt><w:sdtPr><w:text/></w:sdtPr><w:sdtContent><w:p><w:r><w:t>x</w:t></w:r></w:p></w:sdtContent></w:sdt>`, "")
	body, err := doc.Body()
	if err != nil {
		t.Fatal(err)
	}
	body.Blocks()[0].(lauda.Paragraph).AddLink("https://example.com", "no")
	if err := doc.Err(); !errors.Is(err, lauda.ErrUnsupported) {
		t.Error(err)
	}
}
