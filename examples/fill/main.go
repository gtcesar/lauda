// Fills the marks ${name} of a .docx or .odt template.
//
// List the marks:  go run ./examples/fill template.docx
// Fill and save:   go run ./examples/fill template.docx output.docx name=Ana city="São Paulo"
package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/docx"
	"github.com/gtcesar/lauda/odt"
)

func main() {
	if len(os.Args) < 2 {
		log.Fatal("usage: fill template.docx|odt [output name=value ...]")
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

	names, err := doc.Variables()
	if err != nil {
		log.Fatal(err)
	}
	if len(os.Args) == 2 {
		fmt.Println(strings.Join(names, "\n"))
		return
	}

	values := map[string]string{}
	for _, pair := range os.Args[3:] {
		name, value, found := strings.Cut(pair, "=")
		if !found {
			log.Fatalf("expected name=value, got %q", pair)
		}
		// The shell passes \n as two characters.
		values[name] = strings.ReplaceAll(value, `\n`, "\n")
	}
	count, err := doc.SetValues(values)
	if err != nil {
		log.Fatal(err)
	}
	if err := doc.SaveFile(os.Args[2]); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%d marks filled, saved to %s\n", count, os.Args[2])
}
