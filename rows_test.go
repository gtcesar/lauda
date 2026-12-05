package lauda_test

import (
	"errors"
	"image"
	"strings"
	"testing"

	"github.com/gtcesar/lauda"
)

// grid writes a table with a two column cell, a merge of three rows and a
// header, and opens it again.
func grid(t *testing.T, doc lauda.Editor) lauda.Editor {
	t.Helper()
	table := template(t, doc).AddTable(lauda.TableStyle{Borders: true})
	row := table.AddRow(lauda.RowStyle{Header: true})
	row.AddCell(lauda.Cm(4)).AddText("Part")
	row.AddCell(lauda.Cm(4)).AddText("Test")
	row.AddCell(lauda.Cm(4)).AddText("Result")
	row = table.AddRow()
	row.AddCell(lauda.Cm(4), lauda.CellStyle{RowSpan: 3}).AddText("hook")
	row.AddCell(lauda.Cm(4)).AddText("visual")
	row.AddCell(lauda.Cm(4)).AddText("ok")
	row = table.AddRow()
	row.AddCell(lauda.Cm(4)).AddText("load")
	row.AddCell(lauda.Cm(4)).AddText("ok too")
	row = table.AddRow()
	row.AddCell(lauda.Cm(4)).AddText("wear")
	row.AddCell(lauda.Cm(4)).AddText("fine")
	row = table.AddRow()
	row.AddCell(lauda.Cm(8), lauda.CellStyle{ColSpan: 2, Background: "DDDDDD"}).
		AddParagraph(lauda.ParagraphStyle{Align: lauda.AlignRight}).
		AddText("Total", lauda.TextStyle{Bold: true, Color: "C00000"})
	row.AddCell(lauda.Cm(4)).AddText("3")
	return reopen(t, doc)
}

const headerRow = "|Part|Test|Result|\n"

func TestRemoveRow(t *testing.T) {
	for name, original := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			doc := grid(t, original)
			rows := func() []lauda.Row { return tableIn(t, template(t, doc)).Rows() }
			step := func(index int, want string) {
				t.Helper()
				row := rows()[index]
				if err := row.Remove(); err != nil {
					t.Fatal(err)
				}
				if err := row.Remove(); !errors.Is(err, lauda.ErrInvalidReference) {
					t.Errorf("removing twice: %v", err)
				}
				doc = reopen(t, doc)
				if got := read(t, doc); got != want {
					t.Errorf("table:\n%s\nwant:\n%s", got, want)
				}
			}
			// The first row of the merge: its content goes down.
			step(1, headerRow+"|hook|load|ok too|\n|wear|fine|\n|Total|3|")
			// The last row of the merge.
			step(2, headerRow+"|hook|load|ok too|\n|Total|3|")
			step(0, "|hook|load|ok too|\n|Total|3|")
			step(0, "|Total|3|")
			step(0, "")
		})
	}
}

func TestRemoveMiddleOfMerge(t *testing.T) {
	for name, original := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			doc := grid(t, original)
			if err := tableIn(t, template(t, doc)).Rows()[2].Remove(); err != nil {
				t.Fatal(err)
			}
			doc = reopen(t, doc)
			want := headerRow + "|hook|visual|ok|\n|wear|fine|\n|Total|3|"
			if got := read(t, doc); got != want {
				t.Errorf("table:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

func TestRemoveRowRefuses(t *testing.T) {
	picture := pngBytes(t, image.NewRGBA(image.Rect(0, 0, 4, 4)))
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			table := template(t, doc).AddTable()
			table.AddRow().AddCell(lauda.Cm(4)).AddImage(picture)
			table.AddRow().AddCell(lauda.Cm(4)).AddText("x")
			doc = reopen(t, doc)
			was := mainXML(t, doc)
			if err := tableIn(t, template(t, doc)).Rows()[0].Remove(); !errors.Is(err, lauda.ErrUnsupported) {
				t.Errorf("Remove = %v", err)
			}
			if mainXML(t, doc) != was {
				t.Error("a refusal changed the content")
			}
		})
	}
}

func TestAddRowToExistingTable(t *testing.T) {
	for name, original := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			doc := grid(t, original)
			table := tableIn(t, template(t, doc))
			row := table.AddRow()
			cells := row.Cells()
			if len(cells) != 2 {
				t.Fatalf("%d cells", len(cells))
			}
			cells[0].AddText("Sum")
			cells[1].AddText("4").AddText("!")
			table.AddRow(lauda.RowStyle{Height: lauda.Cm(1), NoSplit: true}).Cells()[1].AddText("5")
			doc = reopen(t, doc)
			want := headerRow + "|hook|visual|ok|\n|load|ok too|\n|wear|fine|\n|Total|3|\n|Sum|4!|\n||5|"
			if got := read(t, doc); got != want {
				t.Errorf("table:\n%s\nwant:\n%s", got, want)
			}
			xml := mainXML(t, doc)
			counts := map[string]int{`w:fill="DDDDDD"`: 3, `w:val="C00000"`: 4, `<w:jc w:val="right"/>`: 3, `<w:gridSpan w:val="2"/>`: 3}
			if doc.Format() == lauda.ODT {
				counts = map[string]int{`table:number-columns-spanned="2"`: 3}
				// Three cells of a kind share a style; the text keeps its span.
				if got := strings.Count(xml, `>Sum</text:span>`); got != 1 {
					t.Errorf("the new text has no span: %s", xml)
				}
			}
			for part, want := range counts {
				if got := strings.Count(xml, part); got != want {
					t.Errorf("%s: %d, want %d in %s", part, got, want, xml)
				}
			}

			// The new row takes no cells of its own.
			tableIn(t, template(t, doc)).AddRow().AddCell(lauda.Cm(1))
			if err := doc.Save(discard{}); !errors.Is(err, lauda.ErrUnsupported) {
				t.Errorf("Save = %v", err)
			}
		})
	}
}

// A row that follows one inside a vertical merge is not part of the merge.
func TestAddRowAfterMerge(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			table := template(t, doc).AddTable()
			row := table.AddRow(lauda.RowStyle{Header: true})
			row.AddCell(lauda.Cm(4)).AddText("h")
			row.AddCell(lauda.Cm(4)).AddText("i")
			row = table.AddRow()
			row.AddCell(lauda.Cm(4), lauda.CellStyle{RowSpan: 2}).AddText("tall")
			row.AddCell(lauda.Cm(4)).AddText("a")
			table.AddRow().AddCell(lauda.Cm(4)).AddText("b")
			doc = reopen(t, doc)
			cells := tableIn(t, template(t, doc)).AddRow().Cells()
			if len(cells) != 2 {
				t.Fatalf("%d cells", len(cells))
			}
			cells[0].AddText("new")
			cells[1].AddList().AddItem().AddText("item")
			doc = reopen(t, doc)
			if got, want := read(t, doc), "|h|i|\n|tall|a|\n|b|\n|new|item|"; strings.ReplaceAll(got, "/", "") != want {
				t.Errorf("table:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

// After a header row alone, the new row is an ordinary one.
func TestAddRowAfterHeader(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			template(t, doc).AddTable().AddRow(lauda.RowStyle{Header: true}).AddCell(lauda.Cm(4)).AddText("h")
			doc = reopen(t, doc)
			tableIn(t, template(t, doc)).AddRow().Cells()[0].AddText("first")
			xml := mainXML(t, doc)
			if doc.Format() == lauda.DOCX && strings.Count(xml, "tblHeader") != 1 ||
				doc.Format() == lauda.ODT && !strings.Contains(xml, "</table:table-header-rows><table:table-row") {
				t.Errorf("header: %s", xml)
			}
		})
	}
}

func TestRowsWrittenAsRepeated(t *testing.T) {
	doc := odtWith(t, `<table:table xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0">`+
		`<table:table-column table:number-columns-repeated="3"/>`+
		`<table:table-row table:number-rows-repeated="2"><table:table-cell table:number-columns-repeated="3"><text:p>x</text:p></table:table-cell></table:table-row>`+
		`<table:table-row><table:table-cell table:number-rows-spanned="2" table:number-columns-spanned="2"><text:p>big</text:p></table:table-cell><table:covered-table-cell/><table:table-cell><text:p>c</text:p></table:table-cell></table:table-row>`+
		`<table:table-row><table:covered-table-cell table:number-columns-repeated="2"/><table:table-cell><text:p>d</text:p></table:table-cell></table:table-row>`+
		`</table:table>`)
	table := tableIn(t, template(t, doc))
	if got := len(table.AddRow().Cells()); got != 2 {
		t.Errorf("new row of %d cells", got)
	}
	rows := table.Rows()
	if err := rows[1].Remove(); err != nil {
		t.Fatal(err)
	}
	if err := rows[0].Remove(); err != nil { // one of the two
		t.Fatal(err)
	}
	xml := mainXML(t, doc)
	if strings.Contains(xml, "number-rows-repeated=\"2\"") || strings.Contains(xml, "number-rows-spanned") ||
		!strings.Contains(xml, `<table:table-row><table:table-cell table:number-columns-spanned="2"><text:p>big</text:p></table:table-cell><table:covered-table-cell/><table:table-cell><text:p>d</text:p>`) {
		t.Errorf("table: %s", xml)
	}
}

// Every kind of first content goes well in a cell of a new row.
func TestFirstContentOfACell(t *testing.T) {
	picture := pngBytes(t, image.NewRGBA(image.Rect(0, 0, 4, 4)))
	adds := map[string]func(lauda.Container){
		"heading": func(c lauda.Container) { c.AddHeading(2, "t") },
		"styled":  func(c lauda.Container) { c.AddParagraph(lauda.ParagraphStyle{Align: lauda.AlignLeft}).AddText("t") },
		"list":    func(c lauda.Container) { c.AddList().AddItem().AddText("t") },
		"image":   func(c lauda.Container) { c.AddImage(picture) },
		"table":   func(c lauda.Container) { oneCell(c, "t") },
	}
	for kind, add := range adds {
		for name, doc := range blankEditors(t) {
			t.Run(kind+"/"+name, func(t *testing.T) {
				table := template(t, doc).AddTable()
				table.AddRow().AddCell(lauda.Cm(5)).
					AddParagraph(lauda.ParagraphStyle{Align: lauda.AlignCenter}).AddText("x", lauda.TextStyle{Bold: true})
				doc = reopen(t, doc)
				add(tableIn(t, template(t, doc)).AddRow().Cells()[0])
				doc = reopen(t, doc)
				if got := len(tableIn(t, template(t, doc)).Rows()); got != 2 {
					t.Errorf("%d rows", got)
				}
			})
		}
	}
}

// A merged cell keeps its look when it moves down.
func TestMovedMergeKeepsItsLook(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			table := template(t, doc).AddTable()
			row := table.AddRow()
			row.AddCell(lauda.Cm(4), lauda.CellStyle{RowSpan: 2, VAlign: lauda.VAlignMiddle, Background: "ABCDEF"}).AddText("tall")
			row.AddCell(lauda.Cm(4)).AddText("a")
			table.AddRow().AddCell(lauda.Cm(4)).AddText("b")
			doc = reopen(t, doc)
			if err := tableIn(t, template(t, doc)).Rows()[0].Remove(); err != nil {
				t.Fatal(err)
			}
			doc = reopen(t, doc)
			if got := read(t, doc); got != "|tall|b|" {
				t.Errorf("table = %q", got)
			}
			xml := mainXML(t, doc)
			if doc.Format() == lauda.DOCX {
				kept := `<w:vMerge w:val="restart"/><w:shd w:val="clear" w:color="auto" w:fill="ABCDEF"/><w:vAlign w:val="center"/>`
				has(t, xml, kept)
				return
			}
			// The look is in the style the cell with the text points to.
			cell := xml[:strings.Index(xml, ">tall<")]
			cell = cell[strings.LastIndex(cell, "<table:table-cell "):]
			_, name, _ := strings.Cut(cell, `table:style-name="`)
			name, _, _ = strings.Cut(name, `"`)
			_, style, found := strings.Cut(xml, `style:name="`+name+`"`)
			if !found {
				t.Fatalf("no style %q in %s", name, xml)
			}
			style, _, _ = strings.Cut(style, "</style:style>")
			has(t, style, `fo:background-color="#ABCDEF"`, `style:vertical-align="middle"`)
		})
	}
}

// A row written once for several keeps the refusals of any other row.
func TestRemoveARepeatedRowThatHoldsAPicture(t *testing.T) {
	const picture = `<draw:frame xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0"><draw:image/></draw:frame>`
	doc := odtWith(t, `<table:table><table:table-column/><table:table-row table:number-rows-repeated="2">`+
		`<table:table-cell><text:p>`+picture+`</text:p></table:table-cell></table:table-row></table:table>`)
	was := mainXML(t, doc)
	row := tableIn(t, template(t, doc)).Rows()[0]
	if err := row.Remove(); !errors.Is(err, lauda.ErrUnsupported) {
		t.Errorf("Remove = %v", err)
	}
	if mainXML(t, doc) != was {
		t.Errorf("changed: %s", mainXML(t, doc))
	}
}
