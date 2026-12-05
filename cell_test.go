package lauda_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/gtcesar/lauda"
)

var boxed = lauda.CellStyle{
	Borders: lauda.Borders{
		Top:    lauda.Border{Width: lauda.Pt(1.5), Color: "FF0000"},
		Bottom: lauda.Border{Color: "0000FF"},
		Left:   lauda.Border{None: true},
	},
	Margins: &lauda.Margins{Top: lauda.Cm(0.2), Right: lauda.Cm(0.5), Bottom: 0, Left: lauda.Cm(1)},
}

func TestCellFormats(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			table := template(t, doc).AddTable()
			table.AddRow().AddCell(lauda.Cm(5), boxed).AddText("x")
			xml := mainXML(t, reopen(t, doc))
			if doc.Format() == lauda.DOCX {
				has(t, xml,
					`<w:tcBorders><w:top w:val="single" w:sz="12" w:space="0" w:color="FF0000"/><w:left w:val="nil"/><w:bottom w:val="single" w:sz="4" w:space="0" w:color="0000FF"/></w:tcBorders>`,
					`<w:tcMar><w:top w:w="113" w:type="dxa"/><w:left w:w="567" w:type="dxa"/><w:bottom w:w="0" w:type="dxa"/><w:right w:w="283" w:type="dxa"/></w:tcMar>`)
				return
			}
			has(t, xml, `fo:padding-left="1cm"`, `fo:padding-right="0.5cm"`, `fo:padding-top="0.2cm"`, `fo:padding-bottom="0cm"`,
				`fo:border-top="1.5pt solid #FF0000"`, `fo:border-left="none"`, `fo:border-bottom="0.5pt solid #0000FF"`)
			if strings.Contains(xml, "fo:border-right") {
				t.Errorf("a side not asked: %s", xml)
			}
		})
	}
}

// The sides not asked keep the lines of the table.
func TestCellBordersInFramedTable(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			table := template(t, doc).AddTable(lauda.TableStyle{Borders: true})
			table.AddRow().AddCell(lauda.Cm(5), lauda.CellStyle{Borders: lauda.Borders{Top: lauda.Border{None: true}}})
			xml := mainXML(t, reopen(t, doc))
			if doc.Format() == lauda.DOCX {
				has(t, xml, `<w:tcBorders><w:top w:val="nil"/></w:tcBorders>`, `<w:insideH w:val="single"`)
				return
			}
			has(t, xml, `fo:border-top="none"`, `fo:border-left="0.5pt solid #000000"`, `fo:border-right="0.5pt solid #000000"`, `fo:border-bottom="0.5pt solid #000000"`)
			if strings.Contains(xml, `fo:border="`) {
				t.Errorf("shorthand beside the sides: %s", xml)
			}
		})
	}
}

// A cell merged over rows keeps its lines on the rows it covers, and a row
// added to the document afterwards copies them.
func TestCellBordersMergedAndCopied(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			table := template(t, doc).AddTable()
			style := boxed
			style.RowSpan = 2
			first := table.AddRow()
			first.AddCell(lauda.Cm(3), style).AddText("a")
			first.AddCell(lauda.Cm(3), boxed).AddText("b")
			table.AddRow().AddCell(lauda.Cm(3), boxed).AddText("c")
			doc = reopen(t, doc)
			body, err := doc.Body()
			if err != nil {
				t.Fatal(err)
			}
			tableIn(t, body).AddRow()
			xml := mainXML(t, reopen(t, doc))
			if doc.Format() == lauda.DOCX {
				// Three cells written, the covered one and the two of the new row.
				if got := strings.Count(xml, "<w:tcBorders>"); got != 6 {
					t.Errorf("cells with borders = %d: %s", got, xml)
				}
			}
		})
	}
}

func TestCellFormatsRefused(t *testing.T) {
	for _, style := range []lauda.CellStyle{
		{Borders: lauda.AllBorders(lauda.Border{Width: lauda.Pt(30)})},
		{Borders: lauda.Borders{Right: lauda.Border{Color: "blue"}}},
		{Margins: &lauda.Margins{Left: lauda.Cm(-1)}},
	} {
		for name, doc := range blankEditors(t) {
			template(t, doc).AddTable().AddRow().AddCell(lauda.Cm(3), style)
			if err := doc.Save(discard{}); !errors.Is(err, lauda.ErrInvalidStyle) {
				t.Errorf("%s %+v: %v", name, style, err)
			}
		}
	}
}

// A table with no width of its own is as wide as its columns in both formats.
func TestTableAsWideAsItsColumns(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			row := template(t, doc).AddTable().AddRow()
			row.AddCell(lauda.Cm(3))
			row.AddCell(lauda.Cm(4))
			saveAndOpen(t, doc)
			xml := mainXML(t, reopen(t, doc))
			if doc.Format() == lauda.DOCX {
				has(t, xml, `<w:gridCol w:w="1701"/><w:gridCol w:w="2268"/>`)
				return
			}
			has(t, xml, `style:width="7cm"`, `table:align="left"`)
		})
	}
	// A column of no width leaves the table to fill the page.
	doc := blankEditors(t)["odt"]
	row := template(t, doc).AddTable().AddRow()
	row.AddCell(lauda.Cm(3))
	row.AddCell(0)
	if xml := mainXML(t, reopen(t, doc)); strings.Contains(xml, "style:width") || strings.Contains(xml, "table:align") {
		t.Errorf("width of a table with an unsized column: %s", xml)
	}
}

// Fitting the width keeps the section that starts at the table.
func TestSectionStartingAtTable(t *testing.T) {
	for _, align := range []lauda.Align{lauda.AlignDefault, lauda.AlignCenter} {
		for name, doc := range blankEditors(t) {
			template(t, doc).AddText("one")
			if _, err := doc.AddSection(lauda.PageStyle{Orientation: lauda.Landscape, FirstNumber: 5}); err != nil {
				t.Fatal(err)
			}
			template(t, doc).AddTable(lauda.TableStyle{Align: align}).AddRow().AddCell(lauda.Cm(3))
			saveAndOpen(t, doc)
			again := reopen(t, doc)
			if all, err := again.Sections(); err != nil || len(all) != 2 {
				t.Errorf("%s: sections = %d (%v)", name, len(all), err)
			}
			if name == "odt" {
				has(t, mainXML(t, again), `style:page-number="5"`, `style:width="3cm"`)
			}
		}
	}
}
