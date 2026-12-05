package lauda_test

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"strings"
	"testing"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/docx"
	"github.com/gtcesar/lauda/odt"
)

// blankEditors returns an empty document of each format.
func blankEditors(t *testing.T) map[string]lauda.Editor {
	t.Helper()
	word, err := docx.New()
	if err != nil {
		t.Fatal(err)
	}
	open, err := odt.New()
	if err != nil {
		t.Fatal(err)
	}
	return map[string]lauda.Editor{"docx": word, "odt": open}
}

func template(t *testing.T, doc lauda.Editor) lauda.Container {
	t.Helper()
	body, err := doc.Body()
	if err != nil {
		t.Fatal(err)
	}
	return body
}

// saveAndOpen checks that what was written opens again.
func saveAndOpen(t *testing.T, doc lauda.Editor) {
	t.Helper()
	var saved bytes.Buffer
	if err := doc.Save(&saved); err != nil {
		t.Fatal(err)
	}
	var err error
	if doc.Format() == lauda.DOCX {
		_, err = docx.OpenBytes(saved.Bytes())
	} else {
		_, err = odt.OpenBytes(saved.Bytes())
	}
	if err != nil {
		t.Fatal(err)
	}
}

// mainXML is the part that holds the body.
func mainXML(t *testing.T, doc lauda.Editor) string {
	t.Helper()
	if doc.Format() == lauda.DOCX {
		return part(t, doc, "word/document.xml")
	}
	return part(t, doc, "content.xml")
}

func lines(t *testing.T, doc lauda.Editor) string {
	t.Helper()
	return strings.Join(strings.Fields(text(t, doc)), " ")
}

func TestRepeatRow(t *testing.T) {
	picture := pngBytes(t, image.NewRGBA(image.Rect(0, 0, 4, 4)))
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			body := template(t, doc)
			table := body.AddTable(lauda.TableStyle{Borders: true})
			table.AddRow(lauda.RowStyle{Header: true}).AddCell(lauda.Cm(5)).AddText("Item")
			table.AddRow().AddCell(lauda.Cm(5)).AddText("${item} of ${customer}: ${photo}")
			table.AddRow().AddCell(lauda.Cm(5)).AddText("end")
			body.AddText("${item}") // not in a table, so not repeated nor filled

			var kept lauda.Fragment
			n, err := doc.RepeatRow("item", 3, func(i int, row lauda.Fragment) error {
				kept = row
				if _, err := row.SetValue("item", fmt.Sprint("n", i+1)); err != nil {
					return err
				}
				_, err := row.SetImage("photo", picture)
				return err
			})
			if err != nil || n != 1 {
				t.Fatalf("repeated = %d, %v", n, err)
			}
			if _, err := doc.SetValue("customer", "Acme"); err != nil {
				t.Fatal(err)
			}
			want := "Item n1 of Acme: n2 of Acme: n3 of Acme: end ${item}"
			if got := lines(t, doc); got != want {
				t.Errorf("text = %q", got)
			}
			if _, err := kept.SetValue("item", "late"); !errors.Is(err, lauda.ErrInvalidReference) {
				t.Errorf("fragment kept: %v", err)
			}
			xml := mainXML(t, doc)
			if strings.Contains(xml, "lauda:copy") || strings.Contains(xml, "lauda:end") {
				t.Errorf("markers left: %s", xml)
			}
			// Each picture has its own number or name.
			ids := []string{`<wp:docPr id="1"`, `<wp:docPr id="2"`, `<wp:docPr id="3"`}
			if name == "odt" {
				ids = []string{`draw:name="Picture`}
			}
			for _, id := range ids {
				if !strings.Contains(xml, id) {
					t.Errorf("missing %s", id)
				}
			}
			saveAndOpen(t, doc)
		})
	}
}

func TestRepeatZeroRows(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			body := template(t, doc)
			body.AddText("before")
			cell := body.AddTable().AddRow().AddCell(lauda.Cm(8))
			cell.AddTable().AddRow().AddCell(lauda.Cm(5)).AddText("${item}")
			body.AddText("after")

			n, err := doc.RepeatRow("${item}", 0, nil)
			if err != nil || n != 1 {
				t.Fatalf("repeated = %d, %v", n, err)
			}
			// The inner table is left without rows and goes away; the outer cell stays.
			xml := mainXML(t, doc)
			if got := strings.Count(xml, "<w:tbl>") + strings.Count(xml, "<table:table "); got != 1 {
				t.Errorf("tables = %d: %s", got, xml)
			}
			if name == "docx" && !strings.Contains(xml, "<w:p/></w:tc>") {
				t.Errorf("cell without paragraph: %s", xml)
			}
			if got := lines(t, doc); got != "before after" {
				t.Errorf("text = %q", got)
			}
			saveAndOpen(t, doc)
		})
	}
}

func TestRepeatBlockNested(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			body := template(t, doc)
			for _, line := range []string{"start", "${test}", "Test ${n}", "${note}"} {
				body.AddText(line)
			}
			table := body.AddTable()
			table.AddRow().AddCell(lauda.Cm(5)).AddText("${reading}")
			for _, line := range []string{"${/test}", "${annex}", "annex", "${/annex}", "${extra}", "extra", "${/extra}", "stop"} {
				body.AddText(line)
			}

			n, err := doc.RepeatBlock("test", 2, func(i int, item lauda.Fragment) error {
				if _, err := item.SetValue("n", fmt.Sprint(i+1)); err != nil {
					return err
				}
				if _, err := item.SetBlock("note", func(c lauda.Container) { c.AddText(fmt.Sprint("note", i+1)) }); err != nil {
					return err
				}
				_, err := item.RepeatRow("reading", i+1, func(j int, row lauda.Fragment) error {
					_, err := row.SetValue("reading", fmt.Sprintf("r%d.%d", i+1, j+1))
					return err
				})
				return err
			})
			if err != nil || n != 1 {
				t.Fatalf("repeated = %d, %v", n, err)
			}
			if _, err := doc.RepeatBlock("annex", 0, nil); err != nil {
				t.Fatal(err)
			}
			if _, err := doc.RepeatBlock("extra", 1, nil); err != nil {
				t.Fatal(err)
			}
			want := "start Test 1 note1 r1.1 Test 2 note2 r2.1 r2.2 extra stop"
			if got := lines(t, doc); got != want {
				t.Errorf("text = %q", got)
			}
			saveAndOpen(t, doc)
		})
	}
}

func TestRepeatFailureChangesNothing(t *testing.T) {
	boom := errors.New("boom")
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			body := template(t, doc)
			body.AddText("${a}")
			body.AddText("one ${x}")
			body.AddText("${/a}")
			body.AddTable().AddRow().AddCell(lauda.Cm(5)).AddText("two ${x}")
			before := lines(t, doc)

			fail := func(i int, item lauda.Fragment) error {
				item.SetValue("x", "filled")
				if i == 1 {
					return boom
				}
				return nil
			}
			if _, err := doc.RepeatBlock("a", 3, fail); !errors.Is(err, boom) {
				t.Errorf("block: %v", err)
			}
			if _, err := doc.RepeatRow("x", 3, fail); !errors.Is(err, boom) {
				t.Errorf("row: %v", err)
			}
			if got := lines(t, doc); got != before {
				t.Errorf("text = %q", got)
			}
			if xml := mainXML(t, doc); strings.Contains(xml, "lauda:copy") {
				t.Errorf("markers left: %s", xml)
			}
		})
	}
}

func TestRepeatRefusals(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			body := template(t, doc)
			// A merge that joins a header row to a row of content.
			table := body.AddTable()
			row := table.AddRow(lauda.RowStyle{Header: true})
			row.AddCell(lauda.Cm(3), lauda.CellStyle{RowSpan: 2}).AddText("${top}")
			row.AddCell(lauda.Cm(3)).AddText("a")
			table.AddRow().AddCell(lauda.Cm(3)).AddText("${below}")
			body.AddTable().AddRow().AddCell(lauda.Cm(3)).AddText("${noted}").AddFootnote().AddText("note")
			body.AddText("${open}")
			body.AddText("${/close}")

			for _, mark := range []string{"top", "below", "noted"} {
				if _, err := doc.RepeatRow(mark, 2, nil); !errors.Is(err, lauda.ErrUnsupported) {
					t.Errorf("%s: %v", mark, err)
				}
			}
			for _, block := range []string{"open", "close"} {
				if _, err := doc.RepeatBlock(block, 2, nil); !errors.Is(err, lauda.ErrInvalidReference) {
					t.Errorf("%s: %v", block, err)
				}
			}
			if _, err := doc.RepeatRow("noted", -1, nil); err == nil {
				t.Error("negative count accepted")
			}
			if n, err := doc.RepeatRow("absent", 2, nil); n != 0 || err != nil {
				t.Errorf("absent = %d, %v", n, err)
			}
		})
	}
}

// A block may sit in a cell or a header, which must not be taken for a table
// left without rows.
func TestRepeatBlockInACellAndAHeader(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			body := template(t, doc)
			cell := body.AddTable().AddRow().AddCell(lauda.Cm(8))
			section, err := doc.Section()
			if err != nil {
				t.Fatal(err)
			}
			header, err := section.Header()
			if err != nil {
				t.Fatal(err)
			}
			for _, c := range []lauda.Container{cell, header} {
				for _, line := range []string{"${twice}", "T", "${/twice}", "${none}", "N", "${/none}"} {
					c.AddText(line)
				}
			}
			if n, err := doc.RepeatBlock("twice", 2, nil); err != nil || n != 2 {
				t.Fatalf("repeated = %d, %v", n, err)
			}
			if n, err := doc.RepeatBlock("none", 0, nil); err != nil || n != 2 {
				t.Fatalf("removed = %d, %v", n, err)
			}
			if got := lines(t, doc); got != "T T T T" {
				t.Errorf("text = %q", got)
			}
			saveAndOpen(t, doc)
		})
	}
}

// A row written by Word has identifiers, and may have a bookmark.
func TestRepeatDocxRowOfWord(t *testing.T) {
	doc := docxWith(t, `<w:tbl><w:tr xmlns:w14="http://schemas.microsoft.com/office/word/2010/wordml" w14:paraId="1A2B3C4D">`+
		`<w:tc><w:p w14:paraId="5E6F7A8B"><w:bookmarkStart w:id="3" w:name="here"/><w:r><w:t>${x}</w:t></w:r><w:bookmarkEnd w:id="3"/></w:p></w:tc></w:tr></w:tbl>`, `<w:p/>`)
	if _, err := doc.RepeatRow("x", 3, nil); err != nil {
		t.Fatal(err)
	}
	xml := part(t, doc, "word/document.xml")
	if got := strings.Count(xml, `w:name="here"`); got != 1 {
		t.Errorf("bookmarks = %d", got)
	}
	if got := strings.Count(xml, "paraId="); got != 2 {
		t.Errorf("identifiers = %d: %s", got, xml)
	}
	if got := strings.Count(xml, "<w:tr "); got != 3 {
		t.Errorf("rows = %d", got)
	}
}
