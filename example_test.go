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
