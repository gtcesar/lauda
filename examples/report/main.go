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
		Name:      "Nota",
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
		AddText("Relatório nº 001 — exemplo", lauda.TextStyle{Size: 9, Color: "757575"})
	footer, err := page.Footer()
	if err != nil {
		log.Fatal(err)
	}
	footer.AddParagraph(lauda.ParagraphStyle{Align: lauda.AlignCenter}).
		AddText("Página ").AddPageNumber().AddText(" de ").AddPageCount()

	body.AddParagraph(lauda.ParagraphStyle{Align: lauda.AlignCenter, SpaceAfter: lauda.Pt(12)}).
		AddText("Relatório de inspeção", lauda.TextStyle{Bold: true, Size: 18, Color: "1565C0"})

	body.AddParagraph(lauda.ParagraphStyle{SpaceAfter: lauda.Pt(8)}).
		AddText("Cliente: ").
		AddText("Empresa Fictícia Ltda.", lauda.TextStyle{Bold: true}).
		AddText(" (dados inventados)", lauda.TextStyle{Italic: true, Color: "757575"})

	// The headings are collected on save, so the table of contents comes first.
	body.AddTOC(lauda.TOCStyle{Title: "Sumário"})
	body.AddHeading(2, "Itens inspecionados")

	table := body.AddTable(lauda.TableStyle{Width: lauda.Cm(17), Align: lauda.AlignCenter, Borders: true})
	title := lauda.CellStyle{Background: "BBDEFB", VAlign: lauda.VAlignMiddle}
	bold := lauda.TextStyle{Bold: true}

	head := table.AddRow(lauda.RowStyle{Header: true})
	head.AddCell(lauda.Cm(5), title).AddText("Setor", bold)
	head.AddCell(lauda.Cm(8), title).AddText("Item", bold)
	head.AddCell(lauda.Cm(4), title).AddText("Resultado", bold)

	// "Oficina" covers two rows, so the second row has only two cells.
	first := table.AddRow()
	first.AddCell(lauda.Cm(5), lauda.CellStyle{RowSpan: 2, VAlign: lauda.VAlignMiddle}).AddText("Oficina")
	// A footnote appears at the foot of the page of its number.
	first.AddCell(lauda.Cm(8)).AddText("Talha elétrica").
		AddFootnote().AddText("Equipamento fictício, criado para o exemplo.")
	first.AddCell(lauda.Cm(4)).AddText("Aprovado")
	second := table.AddRow()
	second.AddCell(lauda.Cm(8)).AddText("Olhal giratório")
	// A comment for the reviewer, beside the text.
	second.AddCell(lauda.Cm(4)).AddText("Reprovado", lauda.TextStyle{Bold: true, Color: "C62828"}).
		AddComment("Revisor fictício").AddText("Confirmar a medição antes de emitir.")

	total := table.AddRow()
	total.AddCell(lauda.Cm(13), lauda.CellStyle{ColSpan: 2}).
		AddParagraph(lauda.ParagraphStyle{Align: lauda.AlignRight}).AddText("Total de itens", bold)
	total.AddCell(lauda.Cm(4)).AddText("2")

	// A mark that sits alone in its paragraph can become any content.
	body.AddParagraph(lauda.ParagraphStyle{SpaceBefore: lauda.Pt(12)}).AddText("Observações:", bold)
	body.AddText("${observacoes}")
	if _, err := doc.SetBlock("observacoes", func(c lauda.Container) {
		c.AddText("Prazo: 10 dias.\nPagamento à vista.")
		box := c.AddTable(lauda.TableStyle{Width: lauda.Cm(17), Borders: true})
		box.AddRow(lauda.RowStyle{Height: lauda.Cm(2)}).
			AddCell(lauda.Cm(17), lauda.CellStyle{VAlign: lauda.VAlignBottom}).
			AddParagraph(lauda.ParagraphStyle{Align: lauda.AlignCenter}).AddText("Assinatura do responsável")
	}); err != nil {
		log.Fatal(err)
	}

	// A bookmark gives links somewhere to go.
	body.AddHeading(2, "Recomendações").AddBookmark("recomendacoes")
	steps := body.AddList(lauda.ListStyle{Kind: lauda.Numbers})
	steps.AddItem().AddText("Substituir o olhal giratório.")
	steps.AddItem(1).AddText("Usar peça do mesmo fabricante.")
	steps.AddItem(1).AddText("Registrar o número de série.")
	steps.AddItem().AddText("Agendar nova inspeção.")
	items := body.AddList()
	items.AddItem().AddText("Manter a área isolada.")
	items.AddItem().AddText("Avisar o responsável.")
	body.AddParagraph(lauda.ParagraphStyle{Style: "Nota"}).AddText("Prazos contados a partir da emissão.")

	// A gallery: a table without borders, one picture per cell. The pictures
	// are drawn here so the example needs no files.
	body.AddParagraph(lauda.ParagraphStyle{SpaceBefore: lauda.Pt(12), SpaceAfter: lauda.Pt(6)}).AddText("Registro fotográfico:", bold)
	gallery := body.AddTable(lauda.TableStyle{Width: lauda.Cm(17), Align: lauda.AlignCenter}).AddRow()
	for _, c := range []color.RGBA{{R: 21, G: 101, B: 192, A: 255}, {R: 46, G: 125, B: 50, A: 255}, {R: 198, G: 40, B: 40, A: 255}} {
		gallery.AddCell(lauda.Cm(17.0/3)).
			AddParagraph(lauda.ParagraphStyle{Align: lauda.AlignCenter}).
			AddImage(photo(c), lauda.ImageStyle{Width: lauda.Cm(5)})
	}

	// A mark in the middle of a sentence becomes an image; the text stays.
	body.AddParagraph(lauda.ParagraphStyle{SpaceBefore: lauda.Pt(12)}).AddText("Código de conferência: ${codigo}")
	if _, err := doc.SetImage("codigo", checkerboard(), lauda.ImageStyle{Width: lauda.Px(60)}); err != nil {
		log.Fatal(err)
	}

	// A new section starts a new page and may have its own page setup.
	if _, err := doc.AddSection(lauda.PageStyle{Orientation: lauda.Landscape}); err != nil {
		log.Fatal(err)
	}
	body.AddHeading(2, "Anexo em paisagem")
	body.AddParagraph().
		AddText("Voltar às ").AddLink("#recomendacoes", "recomendações").
		AddText(" ou abrir o ").AddLink("https://example.com", "manual").AddText(".")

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
