// Opens a .docx or .odt, lists its parts and saves a copy.
//
// Usage: go run ./examples/open-save input.docx output.docx
package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/docx"
	"github.com/gtcesar/lauda/odt"
)

func main() {
	if len(os.Args) != 3 {
		log.Fatal("usage: open-save input.docx|odt output")
	}
	var doc lauda.Document // either format fits the same variable
	var err error
	if filepath.Ext(os.Args[1]) == ".odt" {
		doc, err = odt.Open(os.Args[1])
	} else {
		doc, err = docx.Open(os.Args[1])
	}
	if err != nil {
		log.Fatal(err)
	}
	for _, part := range doc.Parts() {
		fmt.Println(part)
	}
	if err := doc.SaveFile(os.Args[2]); err != nil {
		log.Fatal(err)
	}
}
