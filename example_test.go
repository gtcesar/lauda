package lauda_test

import (
	"fmt"
	"io"
	"log"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/docx"
	"github.com/gtcesar/lauda/odt"
)

// Filling the marks of a template made in Word or LibreOffice.
func Example_fillATemplate() {
	doc, err := docx.Open("testdata/template.docx")
	if err != nil {
		log.Fatal(err)
	}
	if _, err := doc.SetValue("customer", "Acme Ltd."); err != nil {
		log.Fatal(err)
	}
	if err := doc.Save(io.Discard); err != nil { // or doc.SaveFile
		log.Fatal(err)
	}
}

// The same function writes both formats.
func ExampleEditor() {
	write := func(doc lauda.Editor) {
		body, err := doc.Body()
		if err != nil {
			log.Fatal(err)
		}
		body.AddHeading(1, "Findings")
		row := body.AddTable(lauda.TableStyle{Borders: true}).AddRow()
		row.AddCell(lauda.Cm(8)).AddText("Hoist")
		row.AddCell(lauda.Cm(4)).AddText("Approved", lauda.TextStyle{Bold: true})
		text, err := doc.Text()
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("%s: %q\n", doc.Format(), text)
	}
	word, err := docx.New()
	if err != nil {
		log.Fatal(err)
	}
	open, err := odt.New()
	if err != nil {
		log.Fatal(err)
	}
	write(word)
	write(open)
	// Output:
	// docx: "Findings\nHoist\nApproved"
	// odt: "Findings\nHoist\nApproved"
}

// Problems found while building content are returned when saving.
func Example_errors() {
	doc, err := docx.New()
	if err != nil {
		log.Fatal(err)
	}
	body, err := doc.Body()
	if err != nil {
		log.Fatal(err)
	}
	body.AddText("x", lauda.TextStyle{Color: "blue"})
	fmt.Println(doc.Save(io.Discard))
	// Output: lauda: invalid style: colour "blue"
}

// Reviewing what other people did to a document.
func ExampleDocument_changes() {
	doc, err := docx.Open("testdata/changes.docx")
	if err != nil {
		log.Fatal(err)
	}
	changes, err := doc.Changes()
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(changes[0].Author, changes[0].Text)
	accepted, err := doc.AcceptChanges()
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(accepted, "changes accepted")
	// Output:
	// Beth Sample thirty
	// 12 changes accepted
}

// A row of a template repeated for each item of a list, and a block that is
// shown only in some cases. In a template made in Word or LibreOffice the marks
// are typed in the document.
func ExampleEditor_repeat() {
	doc, err := docx.New()
	if err != nil {
		log.Fatal(err)
	}
	body, err := doc.Body()
	if err != nil {
		log.Fatal(err)
	}
	row := body.AddTable(lauda.TableStyle{Borders: true}).AddRow()
	row.AddCell(lauda.Cm(8)).AddText("${item.name}")
	row.AddCell(lauda.Cm(4)).AddText("${item.result}")
	body.AddText("${remarks}")
	body.AddText("There are rejected items.")
	body.AddText("${/remarks}")

	items := [][2]string{{"Hoist", "Approved"}, {"Swivel eye", "Approved"}}
	_, err = doc.RepeatRow("item.name", len(items), func(i int, row lauda.Fragment) error {
		_, err := row.SetValues(map[string]string{"item.name": items[i][0], "item.result": items[i][1]})
		return err
	})
	if err != nil {
		log.Fatal(err)
	}
	// Nothing was rejected: zero times removes the block.
	if _, err := doc.RepeatBlock("remarks", 0, nil); err != nil {
		log.Fatal(err)
	}
	text, err := doc.Text()
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%q\n", text)
	// Output: "Hoist\nApproved\nSwivel eye\nApproved"
}

func ExampleEditor_inline() {
	doc, err := docx.New()
	if err != nil {
		log.Fatal(err)
	}
	body, err := doc.Body()
	if err != nil {
		log.Fatal(err)
	}
	body.AddText("Result: ${verdict}, as the standard says.")

	_, err = doc.SetInline("verdict", func(p lauda.Paragraph) {
		p.AddText("Rejected", lauda.TextStyle{Bold: true, Color: "C00000"})
		p.AddText(" (see ").AddLink("https://example.com", "the manual").AddText(")")
	})
	if err != nil {
		log.Fatal(err)
	}
	text, err := doc.Text()
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(text)
	// Output: Result: Rejected (see the manual), as the standard says.
}

func ExampleContainer_blocks() {
	doc, err := docx.New()
	if err != nil {
		log.Fatal(err)
	}
	body, err := doc.Body()
	if err != nil {
		log.Fatal(err)
	}
	body.AddHeading(1, "Inspection")
	body.AddText("Approved.")
	body.AddTable().AddRow().AddCell(lauda.Cm(8)).AddText("Hoist")

	for _, block := range body.Blocks() {
		switch b := block.(type) {
		case lauda.Paragraph:
			fmt.Println(b.HeadingLevel(), b.Text())
		case lauda.Table:
			for _, row := range b.Rows() {
				fmt.Println("row with", len(row.Cells()), "cell")
			}
		}
	}
	// Output:
	// 1 Inspection
	// 0 Approved.
	// row with 1 cell
}

func ExampleBlock() {
	doc, err := docx.New()
	if err != nil {
		log.Fatal(err)
	}
	body, err := doc.Body()
	if err != nil {
		log.Fatal(err)
	}
	body.AddText("Draft")
	body.AddText("Supplier: Acme")

	blocks := body.Blocks()
	if err := blocks[0].Remove(); err != nil {
		log.Fatal(err)
	}
	supplier := blocks[1].(lauda.Paragraph)
	if _, err := supplier.Replace("Acme", "Globex"); err != nil {
		log.Fatal(err)
	}
	after, err := supplier.After()
	if err != nil {
		log.Fatal(err)
	}
	after.AddText("Approved.")

	for _, block := range body.Blocks() {
		fmt.Println(block.(lauda.Paragraph).Text())
	}
	// Output:
	// Supplier: Globex
	// Approved.
}

func ExampleTable_rows() {
	doc, err := docx.New()
	if err != nil {
		log.Fatal(err)
	}
	body, err := doc.Body()
	if err != nil {
		log.Fatal(err)
	}
	row := body.AddTable().AddRow()
	row.AddCell(lauda.Cm(4)).AddText("Visual test")
	row.AddCell(lauda.Cm(4)).AddText("approved")

	table := body.Blocks()[0].(lauda.Table)
	cells := table.AddRow().Cells()
	cells[0].AddText("Load test")
	cells[1].AddText("approved")
	if err := table.Rows()[0].Remove(); err != nil {
		log.Fatal(err)
	}

	for _, row := range table.Rows() {
		for _, cell := range row.Cells() {
			fmt.Println(cell.Blocks()[0].(lauda.Paragraph).Text())
		}
	}
	// Output:
	// Load test
	// approved
}

func ExampleTextStyle() {
	doc, err := docx.New()
	if err != nil {
		log.Fatal(err)
	}
	body, err := doc.Body()
	if err != nil {
		log.Fatal(err)
	}
	p := body.AddText("H")
	p.AddText("2", lauda.TextStyle{Position: lauda.Subscript})
	p.AddText("O", lauda.TextStyle{Background: "FFFF00"})
	fmt.Println(p.Text())
	// Output: H2O
}
