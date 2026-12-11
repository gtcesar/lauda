package lauda_test

import (
	"bytes"
	"strconv"
	"testing"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/docx"
	"github.com/gtcesar/lauda/odt"
)

// The benchmarks measure what grows with the size of a report: rows repeated
// from a template and paragraphs added one by one. Twice the size should cost
// about twice the time:
//
//	go test -run '^$' -bench . -benchmem

var benchFormats = []struct {
	name   string
	create func() (lauda.Editor, error)
	open   func([]byte) (lauda.Editor, error)
}{
	{"docx", func() (lauda.Editor, error) { return docx.New() }, func(data []byte) (lauda.Editor, error) { return docx.OpenBytes(data) }},
	{"odt", func() (lauda.Editor, error) { return odt.New() }, func(data []byte) (lauda.Editor, error) { return odt.OpenBytes(data) }},
}

func BenchmarkRepeatRow(b *testing.B) {
	for _, format := range benchFormats {
		doc, err := format.create()
		if err != nil {
			b.Fatal(err)
		}
		body, err := doc.Body()
		if err != nil {
			b.Fatal(err)
		}
		row := body.AddTable(lauda.TableStyle{Borders: true}).AddRow()
		row.AddCell(lauda.Cm(8)).AddText("${name}")
		row.AddCell(lauda.Cm(4)).AddText("${amount}")
		row.AddCell(lauda.Cm(4)).AddText("${price}")
		var template bytes.Buffer
		if err := doc.Save(&template); err != nil {
			b.Fatal(err)
		}
		for _, rows := range []int{1000, 4000, 16000} {
			b.Run(format.name+"/"+strconv.Itoa(rows), func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					doc, err := format.open(template.Bytes())
					if err != nil {
						b.Fatal(err)
					}
					_, err = doc.RepeatRow("name", rows, func(i int, item lauda.Fragment) error {
						_, err := item.SetValues(map[string]string{"name": "Item " + strconv.Itoa(i), "amount": "3", "price": "1.00"})
						return err
					})
					if err != nil {
						b.Fatal(err)
					}
					if err := doc.Save(&bytes.Buffer{}); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}

func BenchmarkAddText(b *testing.B) {
	for _, format := range benchFormats {
		for _, paragraphs := range []int{1000, 4000, 16000} {
			b.Run(format.name+"/"+strconv.Itoa(paragraphs), func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					doc, err := format.create()
					if err != nil {
						b.Fatal(err)
					}
					body, err := doc.Body()
					if err != nil {
						b.Fatal(err)
					}
					for i := range paragraphs {
						body.AddText("A line of the report, with some text in it.", lauda.TextStyle{Bold: i%2 == 0})
					}
					if err := doc.Save(&bytes.Buffer{}); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}

// BenchmarkAddRow appends rows to a table that was already in the document.
func BenchmarkAddRow(b *testing.B) {
	for _, format := range benchFormats {
		doc, err := format.create()
		if err != nil {
			b.Fatal(err)
		}
		body, err := doc.Body()
		if err != nil {
			b.Fatal(err)
		}
		row := body.AddTable(lauda.TableStyle{Borders: true}).AddRow()
		for range 3 {
			row.AddCell(lauda.Cm(5)).AddText("first")
		}
		var template bytes.Buffer
		if err := doc.Save(&template); err != nil {
			b.Fatal(err)
		}
		for _, rows := range []int{1000, 4000, 16000} {
			b.Run(format.name+"/"+strconv.Itoa(rows), func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					doc, err := format.open(template.Bytes())
					if err != nil {
						b.Fatal(err)
					}
					body, err := doc.Body()
					if err != nil {
						b.Fatal(err)
					}
					table := body.Blocks()[0].(lauda.Table)
					for range rows {
						for _, cell := range table.AddRow().Cells() {
							cell.AddText("more")
						}
					}
					if err := doc.Save(&bytes.Buffer{}); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
