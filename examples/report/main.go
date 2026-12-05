// Builds a .docx or an .odt from scratch with a header and footer, named styles, formatted
// text, tables, lists, images, a table of contents, links, a footnote, a comment and
// a second section in landscape.
//
// The same code writes both formats; only the first line differs.
//
// Usage: go run ./examples/report examples/output-report.docx
//
//	go run ./examples/report examples/output-report.odt
package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"log"
	"os"
	"strings"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/docx"
	"github.com/gtcesar/lauda/odt"
)

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: report output.docx|output.odt")
	}
	var doc lauda.Editor
	var err error
	if strings.HasSuffix(os.Args[1], ".odt") {
		doc, err = odt.New()
	} else {
		doc, err = docx.New()
	}
	if err != nil {
		log.Fatal(err)
	}
	body, err := doc.Body()
	if err != nil {
		log.Fatal(err)
	}

	// The font of the document and a style of our own.
	if err := doc.SetDefaultText(lauda.TextStyle{Font: "Arial", Size: 10}); err != nil {
		log.Fatal(err)
	}
	if err := doc.DefineStyle(lauda.NamedStyle{
		Name:      "Remark",
		Paragraph: lauda.ParagraphStyle{IndentLeft: lauda.Cm(0.5), SpaceBefore: lauda.Pt(6)},
		Text:      lauda.TextStyle{Italic: true, Size: 9, Color: "757575"},
	}); err != nil {
		log.Fatal(err)
	}

	// The header and footer of the first section are repeated on every page.
	page, err := doc.Section()
	if err != nil {
		log.Fatal(err)
	}
	header, err := page.Header()
	if err != nil {
		log.Fatal(err)
	}
	header.AddParagraph(lauda.ParagraphStyle{Align: lauda.AlignRight}).
		AddText("Report no. 001 — sample", lauda.TextStyle{Size: 9, Color: "757575"})
	footer, err := page.Footer()
	if err != nil {
		log.Fatal(err)
	}
	footer.AddParagraph(lauda.ParagraphStyle{Align: lauda.AlignCenter}).
		AddText("Page ").AddPageNumber().AddText(" of ").AddPageCount()

	body.AddParagraph(lauda.ParagraphStyle{Align: lauda.AlignCenter, SpaceAfter: lauda.Pt(12)}).
		AddText("Inspection report", lauda.TextStyle{Bold: true, Size: 18, Color: "1565C0"})

	body.AddParagraph(lauda.ParagraphStyle{SpaceAfter: lauda.Pt(8)}).
		AddText("Customer: ").
		AddText("Fictitious Company Ltd.", lauda.TextStyle{Bold: true}).
		AddText(" (made-up data)", lauda.TextStyle{Italic: true, Color: "757575"})

	// The headings are collected on save, so the table of contents comes first.
	body.AddTOC(lauda.TOCStyle{Title: "Contents"})
	body.AddHeading(2, "Inspected items")

	table := body.AddTable(lauda.TableStyle{Width: lauda.Cm(17), Align: lauda.AlignCenter, Borders: true})
	title := lauda.CellStyle{Background: "BBDEFB", VAlign: lauda.VAlignMiddle}
	bold := lauda.TextStyle{Bold: true}

	head := table.AddRow(lauda.RowStyle{Header: true})
	head.AddCell(lauda.Cm(5), title).AddText("Area", bold)
	head.AddCell(lauda.Cm(8), title).AddText("Item", bold)
	head.AddCell(lauda.Cm(4), title).AddText("Result", bold)

	// "Oficina" covers two rows, so the second row has only two cells.
	first := table.AddRow()
	first.AddCell(lauda.Cm(5), lauda.CellStyle{RowSpan: 2, VAlign: lauda.VAlignMiddle}).AddText("Workshop")
	// A footnote appears at the foot of the page of its number.
	first.AddCell(lauda.Cm(8)).AddText("Electric hoist").
		AddFootnote().AddText("Fictitious equipment, made up for the example.")
	first.AddCell(lauda.Cm(4)).AddText("Approved")
	second := table.AddRow()
	second.AddCell(lauda.Cm(8)).AddText("Swivel eye")
	// A comment for the reviewer, beside the text.
	second.AddCell(lauda.Cm(4)).AddText("Rejected", lauda.TextStyle{Bold: true, Color: "C62828"}).
		AddComment("Fictitious reviewer").AddText("Confirm the measurement before issuing.")

	total := table.AddRow()
	total.AddCell(lauda.Cm(13), lauda.CellStyle{ColSpan: 2}).
		AddParagraph(lauda.ParagraphStyle{Align: lauda.AlignRight}).AddText("Total items", bold)
	total.AddCell(lauda.Cm(4)).AddText("2")

	// A mark that sits alone in its paragraph can become any content.
	body.AddParagraph(lauda.ParagraphStyle{SpaceBefore: lauda.Pt(12)}).AddText("Notes:", bold)
	body.AddText("${remarks}")
	if _, err := doc.SetBlock("remarks", func(c lauda.Container) {
		c.AddText("Deadline: 10 days.\nPayment in cash.")
		box := c.AddTable(lauda.TableStyle{Width: lauda.Cm(17), Borders: true})
		box.AddRow(lauda.RowStyle{Height: lauda.Cm(2)}).
			AddCell(lauda.Cm(17), lauda.CellStyle{VAlign: lauda.VAlignBottom}).
			AddParagraph(lauda.ParagraphStyle{Align: lauda.AlignCenter}).AddText("Signature of the person in charge")
	}); err != nil {
		log.Fatal(err)
	}

	// A bookmark gives links somewhere to go.
	body.AddHeading(2, "Recommendations").AddBookmark("recommendations")
	steps := body.AddList(lauda.ListStyle{Kind: lauda.Numbers})
	steps.AddItem().AddText("Replace the swivel eye.")
	steps.AddItem(1).AddText("Use a part from the same maker.")
	steps.AddItem(1).AddText("Record the serial number.")
	steps.AddItem().AddText("Schedule a new inspection.")
	items := body.AddList()
	items.AddItem().AddText("Keep the area isolated.")
	items.AddItem().AddText("Tell the person in charge.")
	body.AddParagraph(lauda.ParagraphStyle{Style: "Remark"}).AddText("Deadlines count from the date of issue.")

	// A gallery: a table without borders, one picture per cell. The pictures
	// are drawn here so the example needs no files.
	body.AddParagraph(lauda.ParagraphStyle{SpaceBefore: lauda.Pt(12), SpaceAfter: lauda.Pt(6)}).AddText("Photo record:", bold)
	gallery := body.AddTable(lauda.TableStyle{Width: lauda.Cm(17), Align: lauda.AlignCenter}).AddRow()
	for _, c := range []color.RGBA{{R: 21, G: 101, B: 192, A: 255}, {R: 46, G: 125, B: 50, A: 255}, {R: 198, G: 40, B: 40, A: 255}} {
		gallery.AddCell(lauda.Cm(17.0/3)).
			AddParagraph(lauda.ParagraphStyle{Align: lauda.AlignCenter}).
			AddImage(photo(c), lauda.ImageStyle{Width: lauda.Cm(5)})
	}

	// A mark in the middle of a sentence becomes an image; the text stays.
	body.AddParagraph(lauda.ParagraphStyle{SpaceBefore: lauda.Pt(12)}).AddText("Verification code: ${code}")
	if _, err := doc.SetImage("code", checkerboard(), lauda.ImageStyle{Width: lauda.Px(60)}); err != nil {
		log.Fatal(err)
	}

	// A new section starts a new page and may have its own page setup.
	if _, err := doc.AddSection(lauda.PageStyle{Orientation: lauda.Landscape}); err != nil {
		log.Fatal(err)
	}
	body.AddHeading(2, "Landscape appendix")
	body.AddParagraph().
		AddText("Back to the ").AddLink("#recommendations", "recommendations").
		AddText(" or open the ").AddLink("https://example.com", "manual").AddText(".")

	if err := doc.SaveFile(os.Args[1]); err != nil {
		log.Fatal(err)
	}
}

// photo stands in for a picture taken during the inspection.
func photo(c color.RGBA) []byte {
	return draw(400, 300, func(x, y int) color.Color {
		if (x-200)*(x-200)+(y-150)*(y-150) < 90*90 {
			return color.White
		}
		return c
	})
}

// checkerboard looks like a small code printed on the report.
func checkerboard() []byte {
	return draw(80, 80, func(x, y int) color.Color {
		if i, j := x/10, y/10; (i*7+j*13+i*j*5)%7 < 3 {
			return color.Black
		}
		return color.White
	})
}

func draw(width, height int, at func(x, y int) color.Color) []byte {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for x := range width {
		for y := range height {
			img.Set(x, y, at(x, y))
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		log.Fatal(err)
	}
	return b.Bytes()
}
