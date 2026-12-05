package lauda_test

// Changes that used to lose content, or to leave a table or a part broken, and
// report nothing.

import (
	"errors"
	"strings"
	"testing"

	"github.com/gtcesar/lauda"
)

// emptyCell is a table of one cell with nothing in it, as read from a file.
func emptyCell(t *testing.T, doc lauda.Editor) (lauda.Editor, lauda.Table) {
	t.Helper()
	template(t, doc).AddTable().AddRow().AddCell(lauda.Cm(4))
	doc = reopen(t, doc)
	return doc, tableIn(t, template(t, doc))
}

func TestTwoReferencesToOneCell(t *testing.T) {
	for name, original := range blankEditors(t) {
		for order, write := range map[string]func(first, second lauda.Cell){
			"table then text": func(first, second lauda.Cell) {
				oneCell(first, "inner")
				second.AddText("kept")
			},
			"text then table": func(first, second lauda.Cell) {
				second.AddText("kept")
				oneCell(first, "inner")
			},
			"table then table": func(first, second lauda.Cell) {
				oneCell(first, "inner")
				oneCell(second, "kept")
			},
		} {
			t.Run(name+" "+order, func(t *testing.T) {
				doc, table := emptyCell(t, reopen(t, original))
				write(table.Rows()[0].Cells()[0], table.Rows()[0].Cells()[0])
				doc = reopen(t, doc)
				got := outline(tableIn(t, template(t, doc)).Rows()[0].Cells()[0].Blocks())
				for _, want := range []string{"kept", "inner"} {
					if !strings.Contains(got, want) {
						t.Errorf("%q is lost:\n%s", want, got)
					}
				}
			})
		}
	}
}

// A paragraph that gave its place to a table cannot be written to without a word.
func TestWritingToTheParagraphATableReplaced(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			cell := template(t, doc).AddTable().AddRow().AddCell(lauda.Cm(4))
			held := cell.Blocks()[0].(lauda.Paragraph)
			oneCell(cell, "inner")
			held.AddText("lost")
			if err := doc.Save(discard{}); !errors.Is(err, lauda.ErrInvalidReference) {
				t.Errorf("Save = %v", err)
			}
		})
	}
}

const tableNS = ` xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0"`

// refusedRemoval checks that removing a row is refused and changes nothing.
func refusedRemoval(t *testing.T, doc lauda.Editor, row int, kind error) {
	t.Helper()
	was := mainXML(t, doc)
	if err := tableIn(t, template(t, doc)).Rows()[row].Remove(); !errors.Is(err, kind) {
		t.Errorf("Remove = %v", err)
	}
	if got := mainXML(t, doc); got != was {
		t.Errorf("a refusal changed the content:\n%s", got)
	}
}

func TestRemoveRowOverContentOfACoveredCell(t *testing.T) {
	for name, covered := range map[string]string{
		"text":     `<w:p><w:r><w:t>hidden</w:t></w:r></w:p>`,
		"bookmark": `<w:p><w:bookmarkStart w:id="1" w:name="here"/><w:bookmarkEnd w:id="1"/></w:p>`,
	} {
		t.Run("docx "+name, func(t *testing.T) {
			refusedRemoval(t, docxWith(t, `<w:tbl><w:tr><w:tc><w:tcPr><w:vMerge w:val="restart"/></w:tcPr>`+
				`<w:p><w:r><w:t>tall</w:t></w:r></w:p></w:tc></w:tr><w:tr><w:tc><w:tcPr><w:vMerge/></w:tcPr>`+
				covered+`</w:tc></w:tr></w:tbl>`, ""), 0, lauda.ErrUnsupported)
		})
	}
	for name, covered := range map[string]string{
		"text":     `<text:p>hidden</text:p>`,
		"bookmark": `<text:p><text:bookmark text:name="here"/></text:p>`,
	} {
		t.Run("odt "+name, func(t *testing.T) {
			refusedRemoval(t, odtWith(t, `<table:table`+tableNS+`><table:table-row><table:table-cell table:number-rows-spanned="2">`+
				`<text:p>tall</text:p></table:table-cell></table:table-row><table:table-row><table:covered-table-cell>`+
				covered+`</table:covered-table-cell></table:table-row></table:table>`), 0, lauda.ErrUnsupported)
		})
	}
}

// Rows written as one over columns written as one, below merged cells.
func TestRemoveRowBelowRepeatedCells(t *testing.T) {
	table := func(last string) string {
		return `<table:table` + tableNS + `>` +
			`<table:table-row><table:table-cell table:number-rows-spanned="2"><text:p>a</text:p></table:table-cell>` +
			`<table:table-cell><text:p>x</text:p></table:table-cell></table:table-row>` +
			`<table:table-row><table:covered-table-cell/>` +
			`<table:table-cell table:number-rows-spanned="2"><text:p>b</text:p></table:table-cell></table:table-row>` +
			`<table:table-row>` + last + `</table:table-row></table:table>`
	}
	refusedRemoval(t, odtWith(t, table(`<table:table-cell table:number-columns-repeated="5000"/>`)), 1, lauda.ErrTooLarge)

	doc := odtWith(t, table(`<table:table-cell/><table:covered-table-cell/>`+
		`<table:table-cell table:number-columns-repeated="3" xml:id="one">`+
		`<text:p xml:id="two">c</text:p></table:table-cell>`))
	if err := tableIn(t, template(t, doc)).Rows()[1].Remove(); err != nil {
		t.Fatal(err)
	}
	xml := mainXML(t, doc)
	for _, id := range []string{`xml:id="one"`, `xml:id="two"`} {
		if n := strings.Count(xml, id); n > 1 {
			t.Errorf("%s written %d times: %s", id, n, xml)
		}
	}
}

// merged counts the places of a table written as covered by a cell above.
func merged(t *testing.T, doc lauda.Editor) int {
	t.Helper()
	if doc.Format() == lauda.DOCX {
		xml := mainXML(t, doc)
		return strings.Count(xml, "<w:vMerge/>") + strings.Count(xml, `<w:vMerge w:val="continue"/>`)
	}
	return strings.Count(mainXML(t, doc), "<table:covered-table-cell")
}

func TestRemoveWhereAMergeOfANewTableStarts(t *testing.T) {
	for name, original := range blankEditors(t) {
		for after, want := range map[string]int{"nothing": 0, "a row": 1} {
			t.Run(name+" "+after, func(t *testing.T) {
				doc := reopen(t, original)
				table := template(t, doc).AddTable()
				row := table.AddRow()
				row.AddCell(lauda.Cm(4)).AddText("h")
				row.AddCell(lauda.Cm(4)).AddText("i")
				row = table.AddRow()
				row.AddCell(lauda.Cm(4), lauda.CellStyle{RowSpan: 3}).AddText("tall")
				row.AddCell(lauda.Cm(4)).AddText("a")
				if after == "a row" {
					table.AddRow().AddCell(lauda.Cm(4)).AddText("b")
				}
				if err := table.Rows()[1].Remove(); err != nil {
					t.Fatal(err)
				}
				row = table.AddRow()
				if after == "nothing" {
					row.AddCell(lauda.Cm(4)).AddText("x")
				}
				row.AddCell(lauda.Cm(4)).AddText("y")
				if got := merged(t, doc); got != want {
					t.Errorf("%d covered places, want %d: %s", got, want, mainXML(t, doc))
				}
				saveAndOpen(t, doc)
			})
		}
	}
}

func TestAddRowTakesTheLookOfTheMergedCell(t *testing.T) {
	doc := docxWith(t, `<w:tbl><w:tr><w:tc><w:tcPr><w:vMerge w:val="restart"/><w:shd w:val="clear" w:fill="DDDDDD"/></w:tcPr>`+
		`<w:p><w:r><w:t>tall</w:t></w:r></w:p></w:tc></w:tr><w:tr><w:tc><w:tcPr><w:vMerge/></w:tcPr><w:p/></w:tc></w:tr></w:tbl>`, "")
	tableIn(t, template(t, doc)).AddRow()
	if xml := mainXML(t, doc); strings.Count(xml, `w:fill="DDDDDD"`) != 2 {
		t.Errorf("the new cell has no fill: %s", xml)
	}
}

func TestRepeatGivenUpLeavesNoNotes(t *testing.T) {
	boom := errors.New("boom")
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			template(t, doc).AddTable().AddRow().AddCell(lauda.Cm(5)).AddText("${x} ${y}")
			_, err := doc.RepeatRow("x", 3, func(i int, item lauda.Fragment) error {
				if i == 2 {
					return boom
				}
				_, err := item.SetInline("y", func(p lauda.Paragraph) {
					p.AddText("v").AddComment("ann").AddText("left over comment")
					p.AddFootnote().AddText("left over note")
				})
				return err
			})
			if !errors.Is(err, boom) {
				t.Fatal(err)
			}
			doc = reopen(t, doc)
			comments, err := doc.Comments()
			if err != nil {
				t.Fatal(err)
			}
			if len(comments) > 0 {
				t.Errorf("comments left: %v", comments)
			}
			if doc.Format() == lauda.DOCX {
				if xml := part(t, doc.(lauda.Document), "word/footnotes.xml"); strings.Contains(xml, "left over") {
					t.Errorf("notes left: %s", xml)
				}
			}
		})
	}
}

func TestBlockMarkWithABookmark(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			body := template(t, doc)
			body.AddText("${a}").AddBookmark("here")
			body.AddText("one")
			body.AddText("${/a}")
			was := mainXML(t, doc)
			if _, err := doc.RepeatBlock("a", 2, nil); !errors.Is(err, lauda.ErrUnsupported) {
				t.Errorf("RepeatBlock = %v", err)
			}
			if mainXML(t, doc) != was {
				t.Error("a refusal changed the content")
			}
		})
	}

	// Word marks where the cursor was; nothing can point to that.
	doc := docxWith(t, `<w:p><w:r><w:t>${a}</w:t></w:r><w:bookmarkStart w:id="0" w:name="_GoBack"/><w:bookmarkEnd w:id="0"/></w:p>`+
		`<w:p><w:r><w:t>one</w:t></w:r></w:p><w:p><w:r><w:t>${/a}</w:t></w:r></w:p>`, "")
	if _, err := doc.RepeatBlock("a", 2, nil); err != nil {
		t.Errorf("RepeatBlock = %v", err)
	}
}

func TestSetTextOfAnEmptyParagraphWithABookmark(t *testing.T) {
	doc := docxWith(t, `<w:p><w:pPr><w:rPr><w:b/></w:rPr></w:pPr><w:bookmarkStart w:id="1" w:name="here"/><w:bookmarkEnd w:id="1"/></w:p>`, "")
	if err := paragraphOf(t, template(t, doc), "").SetText("x"); err != nil {
		t.Fatal(err)
	}
	has(t, mainXML(t, doc), `<w:r><w:rPr><w:b/></w:rPr><w:t`)
}
