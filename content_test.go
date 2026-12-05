package lauda_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/docx"
)

// blank returns a new document and its body.
func blank(t *testing.T) (*docx.Document, lauda.Container) {
	t.Helper()
	doc, err := docx.New()
	if err != nil {
		t.Fatal(err)
	}
	body, err := doc.Body()
	if err != nil {
		t.Fatal(err)
	}
	return doc, body
}

func bodyXML(t *testing.T, doc *docx.Document) string {
	t.Helper()
	all := part(t, doc, "word/document.xml")
	start, end := strings.Index(all, "<w:body>"), strings.Index(all, "<w:sectPr>")
	if start < 0 || end < 0 {
		t.Fatalf("no body or section: %s", all)
	}
	return all[start+len("<w:body>") : end]
}

func TestUnits(t *testing.T) {
	// Lengths are kept in English Metric Units, 914 400 to the inch.
	for got, want := range map[lauda.Length]lauda.Length{lauda.Inch(1): 914_400, lauda.Cm(2): 720_000, lauda.Pt(6): 76_200, lauda.Mm(10): 360_000} {
		if got != want {
			t.Errorf("length = %d, want %d", got, want)
		}
	}
}

func TestNewDocumentOpensAgain(t *testing.T) {
	doc, body := blank(t)
	body.AddText("Hello")

	var saved bytes.Buffer
	if err := doc.Save(&saved); err != nil {
		t.Fatal(err)
	}
	again, err := docx.OpenBytes(saved.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if got := text(t, again); got != "Hello" {
		t.Errorf("text = %q", got)
	}
}

func TestParagraphAndRunFormattingInSchemaOrder(t *testing.T) {
	doc, body := blank(t)
	body.AddParagraph(lauda.ParagraphStyle{
		Align: lauda.AlignJustify, SpaceAfter: lauda.Pt(6), IndentLeft: lauda.Cm(1), KeepNext: true, PageBreakBefore: true,
	}).AddText("a\nb", lauda.TextStyle{
		Font: "Arial", Size: 10.5, Color: "#ff0000", Bold: true, Italic: true, Underline: true, Strike: true,
	}).AddText(" c")

	want := `<w:p><w:pPr><w:keepNext/><w:pageBreakBefore/><w:spacing w:after="120"/><w:ind w:left="567"/><w:jc w:val="both"/></w:pPr>` +
		`<w:r><w:rPr><w:rFonts w:ascii="Arial" w:hAnsi="Arial" w:eastAsia="Arial" w:cs="Arial"/><w:b/><w:bCs/><w:i/><w:iCs/><w:strike/><w:color w:val="FF0000"/><w:sz w:val="21"/><w:szCs w:val="21"/><w:u w:val="single"/></w:rPr>` +
		`<w:t>a</w:t><w:br/><w:t>b</w:t></w:r><w:r><w:t xml:space="preserve"> c</w:t></w:r></w:p>`
	if got := bodyXML(t, doc); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestTableSpansAreCompleted(t *testing.T) {
	doc, body := blank(t)
	table := body.AddTable(lauda.TableStyle{Borders: true})
	row := table.AddRow()
	row.AddCell(lauda.Cm(2)).AddText("a")
	row.AddCell(lauda.Cm(3), lauda.CellStyle{RowSpan: 3}).AddText("b")
	table.AddRow().AddCell(lauda.Cm(2)).AddText("c")
	table.AddRow().AddCell(lauda.Cm(2)).AddText("d")
	table.AddRow().AddCell(lauda.Cm(5), lauda.CellStyle{ColSpan: 2}).AddText("e")

	got := bodyXML(t, doc)
	if n := strings.Count(got, `<w:vMerge w:val="restart"/>`); n != 1 {
		t.Errorf("starts = %d", n)
	}
	// The two rows below receive the continuation cells by themselves.
	if n := strings.Count(got, `<w:vMerge w:val="continue"/>`); n != 2 {
		t.Errorf("continuations = %d", n)
	}
	if n := strings.Count(got, "<w:gridCol "); n != 2 {
		t.Errorf("columns = %d", n)
	}
	if !strings.Contains(got, `<w:gridSpan w:val="2"/>`) {
		t.Error("no column span")
	}
	if text := text(t, doc); strings.ReplaceAll(text, "\n", "") != "abcde" {
		t.Errorf("text = %q", text)
	}
}

func TestTableCellsHaveAnInnerMargin(t *testing.T) {
	doc, body := blank(t)
	body.AddTable(lauda.TableStyle{Borders: true}).AddRow().AddCell(lauda.Cm(2)).AddText("a")

	// The margin comes after the borders, as the schema requires.
	want := `</w:tblBorders><w:tblCellMar><w:left w:w="108" w:type="dxa"/><w:right w:w="108" w:type="dxa"/></w:tblCellMar></w:tblPr>`
	if got := bodyXML(t, doc); !strings.Contains(got, want) {
		t.Errorf("xml = %s", got)
	}
}

func TestCellAlwaysEndsWithAParagraph(t *testing.T) {
	doc, body := blank(t)
	cell := body.AddTable().AddRow().AddCell(0)
	cell.AddTable().AddRow().AddCell(0)
	if got := bodyXML(t, doc); strings.Count(got, `</w:tbl><w:p/></w:tc>`) != 1 {
		t.Errorf("xml = %s", got)
	}
	cell.AddText("after")
	if got := bodyXML(t, doc); !strings.Contains(got, `</w:tbl><w:p><w:r><w:t>after</w:t></w:r></w:p></w:tc>`) {
		t.Errorf("xml = %s", got)
	}
}

func TestSetBlock(t *testing.T) {
	doc := docxWith(t,
		`<w:p><w:r><w:t>before</w:t></w:r></w:p><w:p><w:r><w:t>${ta</w:t></w:r><w:r><w:t>ble}</w:t></w:r></w:p>`+
			`<w:tbl><w:tr><w:tc><w:p><w:r><w:t>${table}</w:t></w:r></w:p></w:tc></w:tr></w:tbl>`+
			`<w:p><w:r><w:t>not: ${table}</w:t></w:r></w:p>`,
		`<w:p><w:r><w:t>${table}</w:t></w:r></w:p>`)

	n, err := doc.SetBlock("${table}", func(c lauda.Container) {
		c.AddTable().AddRow().AddCell(0).AddText("new")
	})
	if err != nil || n != 3 {
		t.Fatalf("replaced = %d, %v", n, err)
	}
	got := part(t, doc, "word/document.xml")
	if !strings.Contains(got, "not: ${table}") {
		t.Error("a mark inside text must not change")
	}
	// Inside a cell, and in the header, a paragraph has to follow the table.
	for _, xml := range []string{got, part(t, doc, "word/header1.xml")} {
		if !strings.Contains(xml, "</w:tbl><w:p/></w:") {
			t.Errorf("no paragraph after the table: %s", xml)
		}
	}
	if got := text(t, doc); !strings.Contains(got, "before\nnew\nnew") {
		t.Errorf("text = %q", got)
	}
}

func TestInvalidColorIsReportedOnSave(t *testing.T) {
	doc, body := blank(t)
	body.AddText("x", lauda.TextStyle{Color: "blue"})
	if err := doc.Save(&bytes.Buffer{}); !errors.Is(err, lauda.ErrInvalidStyle) {
		t.Errorf("error = %v", err)
	}
}

// Adding to a document written by a real editor keeps what was there.
func TestAddsToAnExistingDocument(t *testing.T) {
	doc, err := docx.Open("testdata/libreoffice.docx")
	if err != nil {
		t.Fatal(err)
	}
	before := text(t, doc)
	body, err := doc.Body()
	if err != nil {
		t.Fatal(err)
	}
	body.AddTable(lauda.TableStyle{Borders: true}).AddRow().AddCell(lauda.Cm(4)).AddText("added")
	if got := text(t, doc); !strings.Contains(got, "added") || len(got) <= len(before) {
		t.Errorf("text = %q", got)
	}
	got := part(t, doc, "word/document.xml")
	if strings.LastIndex(got, "</w:tbl>") > strings.LastIndex(got, "<w:sectPr") {
		t.Error("the table ended up after the section")
	}
}
