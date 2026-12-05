package lauda_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/gtcesar/lauda"
)

// item adds the rows of one item: the first cell covers all of them.
func item(table lauda.Table, mark string, tests ...string) {
	for i, test := range tests {
		row := table.AddRow()
		if i == 0 {
			row.AddCell(lauda.Cm(4), lauda.CellStyle{RowSpan: len(tests)}).AddText(mark)
		}
		row.AddCell(lauda.Cm(4)).AddText(test)
	}
}

func TestRepeatMergedRows(t *testing.T) {
	// The mark may be in any row of the group, and in several.
	for _, mark := range []string{"item", "load", "eye"} {
		for name, doc := range blankEditors(t) {
			t.Run(name+" "+mark, func(t *testing.T) {
				table := template(t, doc).AddTable(lauda.TableStyle{Borders: true})
				table.AddRow(lauda.RowStyle{Header: true}).AddCell(lauda.Cm(8), lauda.CellStyle{ColSpan: 2}).AddText("head")
				item(table, "${item}", "${eye}", "${item} again", "${load}")
				table.AddRow().AddCell(lauda.Cm(8), lauda.CellStyle{ColSpan: 2}).AddText("foot")

				calls := 0
				n, err := doc.RepeatRow(mark, 2, func(i int, rows lauda.Fragment) error {
					calls++
					_, err := rows.SetValues(map[string]string{
						"item": fmt.Sprint("I", i), "eye": fmt.Sprint("e", i), "load": fmt.Sprint("l", i),
					})
					return err
				})
				if err != nil || n != 1 || calls != 2 {
					t.Fatalf("n=%d calls=%d err=%v", n, calls, err)
				}
				want := "head I0 e0 I0 again l0 I1 e1 I1 again l1 foot"
				if got := lines(t, doc); got != want {
					t.Errorf("text = %q", got)
				}
				// Each copy starts a merge of its own.
				start := `w:val="restart"`
				if doc.Format() == lauda.ODT {
					start = `table:number-rows-spanned="3"`
				}
				if got := strings.Count(mainXML(t, doc), start); got != 2 {
					t.Errorf("merges = %d", got)
				}
				saveAndOpen(t, doc)
			})
		}
	}
}

func TestRepeatMergedRowsGroups(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			body := template(t, doc)
			table := body.AddTable()
			item(table, "${a}", "1", "2")
			item(table, "${a}", "3", "4")
			table.AddRow().AddCell(lauda.Cm(8), lauda.CellStyle{ColSpan: 2}).AddText("end")
			item(body.AddTable(), "${gone}", "x", "y")
			body.AddText("${block}")
			item(body.AddTable(), "T", "${inner}", "z")
			body.AddText("${/block}")

			// Two groups with the mark, one after the other.
			if n, err := doc.RepeatRow("a", 2, nil); err != nil || n != 2 {
				t.Fatal(n, err)
			}
			// Zero times removes the group, and the table left empty.
			if n, err := doc.RepeatRow("gone", 0, nil); err != nil || n != 1 {
				t.Fatal(n, err)
			}
			_, err := doc.RepeatBlock("block", 2, func(i int, block lauda.Fragment) error {
				n, err := block.RepeatRow("inner", 2, func(j int, rows lauda.Fragment) error {
					_, err := rows.SetValue("inner", fmt.Sprintf("%d%d", i, j))
					return err
				})
				if n != 1 {
					t.Errorf("n = %d", n)
				}
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
			want := "${a} 1 2 ${a} 1 2 ${a} 3 4 ${a} 3 4 end " +
				"T 00 z T 01 z T 10 z T 11 z"
			if got := lines(t, doc); got != want {
				t.Errorf("text = %q", got)
			}
			saveAndOpen(t, doc)
		})
	}
}

// Merges that chain: the second starts in a row the first still covers.
func TestRepeatMergedRowsThatChain(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			table := template(t, doc).AddTable()
			first := table.AddRow()
			first.AddCell(lauda.Cm(3), lauda.CellStyle{RowSpan: 2}).AddText("A")
			first.AddCell(lauda.Cm(3)).AddText("b")
			table.AddRow().AddCell(lauda.Cm(3), lauda.CellStyle{RowSpan: 2}).AddText("C")
			table.AddRow().AddCell(lauda.Cm(3)).AddText("${last}")
			if n, err := doc.RepeatRow("last", 2, nil); err != nil || n != 1 {
				t.Fatal(n, err)
			}
			if got := lines(t, doc); got != "A b C ${last} A b C ${last}" {
				t.Errorf("text = %q", got)
			}
			saveAndOpen(t, doc)
		})
	}
}

// Rows that are not side by side in the file cannot be copied together.
func TestRepeatMergedRowsRefused(t *testing.T) {
	cell := func(merge, text string) string {
		return `<w:tc><w:tcPr>` + merge + `</w:tcPr><w:p><w:r><w:t>` + text + `</w:t></w:r></w:p></w:tc>`
	}
	start, goOn := `<w:vMerge w:val="restart"/>`, `<w:vMerge/>`
	for name, rows := range map[string]string{
		"no first cell": `<w:tr>` + cell(goOn, "${x}") + `</w:tr>`,
		"apart": `<w:tr>` + cell(start, "${x}") + `</w:tr><w:sdt><w:sdtContent><w:tr>` +
			cell(goOn, "") + `</w:tr></w:sdtContent></w:sdt>`,
	} {
		doc := docxWith(t, `<w:tbl>`+rows+`</w:tbl>`, "")
		if _, err := doc.RepeatRow("x", 2, nil); !errors.Is(err, lauda.ErrUnsupported) {
			t.Errorf("docx %s: %v", name, err)
		}
	}

	table := ` xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0"`
	for name, rows := range map[string]string{
		"apart": `<table:table-header-rows><table:table-row><table:table-cell table:number-rows-spanned="2">` +
			`<text:p>${x}</text:p></table:table-cell></table:table-row></table:table-header-rows>` +
			`<table:table-row><table:covered-table-cell/></table:table-row>`,
		"repeated": `<table:table-row><table:table-cell table:number-rows-spanned="3"><text:p>${x}</text:p>` +
			`</table:table-cell></table:table-row><table:table-row table:number-rows-repeated="2">` +
			`<table:covered-table-cell/></table:table-row>`,
	} {
		doc := odtWith(t, `<table:table`+table+`>`+rows+`</table:table>`)
		if _, err := doc.RepeatRow("x", 2, nil); !errors.Is(err, lauda.ErrUnsupported) {
			t.Errorf("odt %s: %v", name, err)
		}
	}
}
