// Builds a .docx from scratch with formatted text and tables.
//
// Usage: go run ./examples/report examples/output-report.docx
package main

import (
	"log"
	"os"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/docx"
)

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: report output.docx")
	}
	doc, err := docx.New()
	if err != nil {
		log.Fatal(err)
	}
	body, err := doc.Body()
	if err != nil {
		log.Fatal(err)
	}

	body.AddParagraph(lauda.ParagraphStyle{Align: lauda.AlignCenter, SpaceAfter: lauda.Pt(12)}).
		AddText("Relatório de inspeção", lauda.TextStyle{Bold: true, Size: 18, Color: "1565C0"})

	body.AddParagraph(lauda.ParagraphStyle{SpaceAfter: lauda.Pt(8)}).
		AddText("Cliente: ").
		AddText("Empresa Fictícia Ltda.", lauda.TextStyle{Bold: true}).
		AddText(" (dados inventados)", lauda.TextStyle{Italic: true, Color: "757575"})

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
	first.AddCell(lauda.Cm(8)).AddText("Talha elétrica")
	first.AddCell(lauda.Cm(4)).AddText("Aprovado")
	second := table.AddRow()
	second.AddCell(lauda.Cm(8)).AddText("Olhal giratório")
	second.AddCell(lauda.Cm(4)).AddText("Reprovado", lauda.TextStyle{Bold: true, Color: "C62828"})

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

	if err := doc.SaveFile(os.Args[1]); err != nil {
		log.Fatal(err)
	}
}
