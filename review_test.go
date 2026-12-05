package lauda_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/docx"
	"github.com/gtcesar/lauda/odt"
)

func TestBothFormatsComments(t *testing.T) {
	formats(t, func(t *testing.T, doc lauda.Editor, reopen func() lauda.Editor) {
		body := bodyOf(t, doc)
		p := body.AddText("Load of 500 kg")
		p.AddComment("Anna").AddText("Check ${unit}.")
		p.AddText(" and then")
		body.AddText("end").AddComment("Beth").AddText("Ok")

		again := reopen()
		fill(t, again, map[string]string{"unit": "the unit"})
		comments, err := again.Comments()
		if err != nil || len(comments) != 2 {
			t.Fatalf("comments = %v (%v)", comments, err)
		}
		if c := comments[0]; c.Author != "Anna" || c.Text != "Check the unit." || c.Date.IsZero() {
			t.Errorf("comment = %+v", c)
		}
		if n, err := again.RemoveComments(); err != nil || n != 2 {
			t.Fatalf("removed = %d (%v)", n, err)
		}
		if got := text(t, again); got != "Load of 500 kg and then\nend" {
			t.Errorf("text = %q", got)
		}
		if xml := bodyPart(t, again); strings.Contains(xml, "comment") || strings.Contains(xml, "annotation") {
			t.Error(xml)
		}
	})
}

func TestCommentsOnlyInTheBody(t *testing.T) {
	formats(t, func(t *testing.T, doc lauda.Editor, _ func() lauda.Editor) {
		bodyOf(t, doc).AddText("a").AddComment("x").AddComment("y")
		if err := doc.Save(io.Discard); !errors.Is(err, lauda.ErrUnsupported) {
			t.Errorf("Save = %v", err)
		}
	})
}

// The same document with tracked changes, written as .docx and converted to
// .odt by LibreOffice.
func openChanges(t *testing.T, name string) lauda.Document {
	t.Helper()
	var doc lauda.Document
	var err error
	if strings.HasSuffix(name, ".docx") {
		doc, err = docx.Open("testdata/" + name)
	} else {
		doc, err = odt.Open("testdata/" + name)
	}
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

// The text of the body, without the line of the comment, which each format
// reads in a different place.
func bodyText(t *testing.T, doc lauda.Document) string {
	return strings.Replace(text(t, doc), "\nCheck the value.", "", 1)
}

const (
	accepted = "Commented text\nThe term is ten days.\nFirst half and second half.\n" +
		"Before. New part one\nNew part two After.\nStays too.\nNow in bold."
	rejected = "Commented text\nThe term is thirty days.\nFirst half \nand second half.\n" +
		"Before. After.\nStays gone one\nwhole paragraph deleted\ngone two too.\nNow in bold."
)

func TestAcceptAndRejectChanges(t *testing.T) {
	for _, c := range []struct {
		name   string
		accept bool
		want   string
	}{
		{"changes.docx", true, accepted},
		{"changes.docx", false, rejected},
		{"changes.odt", true, accepted},
		{"text-changes.odt", true, accepted},
		{"text-changes.odt", false, rejected},
	} {
		doc := openChanges(t, c.name)
		before, err := doc.Changes()
		if err != nil || len(before) == 0 || before[0].Author != "Beth Sample" || before[0].Text != "thirty" || before[0].Kind != lauda.Deletion {
			t.Fatalf("%s: %+v (%v)", c.name, before, err)
		}
		apply := doc.RejectChanges
		if c.accept {
			apply = doc.AcceptChanges
		}
		if n, err := apply(); err != nil || n != len(before) {
			t.Fatalf("%s: %d (%v)", c.name, n, err)
		}
		if got := bodyText(t, doc); got != c.want {
			t.Errorf("%s accept=%v:\n got %q\nwant %q", c.name, c.accept, got, c.want)
		}
		if left, err := doc.Changes(); err != nil || len(left) != 0 {
			t.Errorf("%s: left over %v (%v)", c.name, left, err)
		}
		if err := doc.Save(io.Discard); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRejectingAFormatChangeIsRefusedInOdt(t *testing.T) {
	doc := openChanges(t, "changes.odt")
	before := text(t, doc)
	if _, err := doc.RejectChanges(); !errors.Is(err, lauda.ErrUnsupported) {
		t.Errorf("err = %v", err)
	}
	if text(t, doc) != before {
		t.Error("the document changed")
	}
}

func TestDocxChangesOfTablesPropertiesAndNotes(t *testing.T) {
	const by = ` w:id="1" w:author="a"`
	body := `<w:tbl><w:tblPr/><w:tblGrid><w:gridCol/></w:tblGrid>` +
		`<w:tr><w:tc><w:p><w:r><w:t>stays</w:t></w:r></w:p></w:tc></w:tr>` +
		`<w:tr><w:trPr><w:ins` + by + `/></w:trPr><w:tc><w:p><w:ins` + by + `><w:r><w:t>new</w:t></w:r></w:ins></w:p></w:tc></w:tr></w:tbl>` +
		`<w:p><w:pPr><w:jc w:val="center"/><w:pPrChange` + by + `><w:pPr><w:jc w:val="right"/></w:pPr></w:pPrChange></w:pPr>` +
		`<w:r><w:rPr><w:b/><w:rPrChange` + by + `><w:rPr><w:i/></w:rPr></w:rPrChange></w:rPr><w:t>x</w:t></w:r></w:p>`

	doc := docxWith(t, body, `<w:p/>`)
	if n, err := doc.RejectChanges(); err != nil || n != 4 {
		t.Fatal(n, err)
	}
	got := part(t, doc, "word/document.xml")
	for _, want := range []string{`<w:pPr><w:jc w:val="right"/></w:pPr>`, `<w:rPr><w:i/></w:rPr>`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in %s", want, got)
		}
	}
	if strings.Contains(got, "new") || strings.Count(got, "<w:tr>") != 1 {
		t.Error(got)
	}

	doc = docxWith(t, body, `<w:p/>`)
	if _, err := doc.AcceptChanges(); err != nil {
		t.Fatal(err)
	}
	got = part(t, doc, "word/document.xml")
	if !strings.Contains(got, "new") || !strings.Contains(got, `<w:jc w:val="center"/>`) || strings.Contains(got, "Change") || strings.Contains(got, "w:ins") {
		t.Error(got)
	}
}

// Rejecting inserted text also takes away the note it brought.
func TestRejectedContentTakesItsNotes(t *testing.T) {
	doc, body := blank(t)
	body.AddText("stays").AddFootnote().AddText("note")
	xml := part(t, doc, "word/document.xml")
	start := strings.Index(xml, `<w:r><w:rPr><w:rStyle`)
	end := strings.Index(xml, `</w:p>`)
	changed := xml[:start] + `<w:ins w:id="9" w:author="a">` + xml[start:end] + `</w:ins>` + xml[end:]
	var saved bytes.Buffer
	if err := doc.Save(&saved); err != nil {
		t.Fatal(err)
	}
	again, err := docx.OpenBytes(replaceInZip(t, saved.Bytes(), "word/document.xml", changed))
	if err != nil {
		t.Fatal(err)
	}
	if n, err := again.RejectChanges(); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if got := text(t, again); got != "stays" {
		t.Errorf("text = %q", got)
	}
}

const controls = `<w:p><w:r><w:t>Customer: </w:t></w:r><w:sdt><w:sdtPr><w:alias w:val="Customer name"/><w:tag w:val="customer"/><w:showingPlcHdr/><w:text/></w:sdtPr>` +
	`<w:sdtContent><w:r><w:rPr><w:rStyle w:val="PlaceholderText"/></w:rPr><w:t>Click here</w:t></w:r></w:sdtContent></w:sdt></w:p>` +
	`<w:sdt><w:sdtPr><w:tag w:val="verdict"/></w:sdtPr><w:sdtContent><w:p><w:pPr><w:jc w:val="center"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>old</w:t></w:r></w:p><w:p><w:r><w:t>rest</w:t></w:r></w:p></w:sdtContent></w:sdt>` +
	`<w:tbl><w:tr><w:sdt><w:sdtPr><w:tag w:val="date"/><w:date w:fullDate="2020-01-01T00:00:00Z"/></w:sdtPr><w:sdtContent><w:tc><w:tcPr/><w:p><w:r><w:t>01/01/2020</w:t></w:r></w:p></w:tc></w:sdtContent></w:sdt></w:tr></w:tbl>` +
	`<w:p><w:sdt><w:sdtPr><w:tag w:val="photo"/><w:picture/></w:sdtPr><w:sdtContent><w:r><w:t/></w:r></w:sdtContent></w:sdt></w:p>`

func TestDocxContentControls(t *testing.T) {
	doc := docxWith(t, controls, `<w:p/>`)
	found, err := doc.Controls()
	if err != nil || len(found) != 4 {
		t.Fatal(found, err)
	}
	if want := (docx.Control{Tag: "customer", Title: "Customer name", Type: "text"}); found[0] != want {
		t.Errorf("control = %+v", found[0])
	}
	if found[1].Type != "richText" || found[1].Text != "old\nrest" || found[2].Type != "date" {
		t.Errorf("controls = %+v", found)
	}
	for name, value := range map[string]string{"Customer name": "Acme", "verdict": "Approved", "date": "05/12/2026"} {
		if n, err := doc.SetControl(name, value); err != nil || n != 1 {
			t.Fatal(name, n, err)
		}
	}
	got := part(t, doc, "word/document.xml")
	for _, want := range []string{
		`<w:sdtContent><w:r><w:t>Acme</w:t></w:r></w:sdtContent>`,
		`<w:sdtContent><w:p><w:pPr><w:jc w:val="center"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>Approved</w:t></w:r></w:p></w:sdtContent>`,
		`<w:tc><w:tcPr/><w:p><w:r><w:t>05/12/2026</w:t></w:r></w:p></w:tc>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in %s", want, got)
		}
	}
	if strings.Contains(got, "showingPlcHdr") || strings.Contains(got, "fullDate") {
		t.Error(got)
	}
	if _, err := doc.SetControl("photo", "x"); !errors.Is(err, lauda.ErrUnsupported) {
		t.Errorf("image: %v", err)
	}
	if n, err := doc.SetControl("nothing", "x"); err != nil || n != 0 {
		t.Error(n, err)
	}
}

// replaceInZip rewrites one file of a package.
func replaceInZip(t *testing.T, data []byte, name, content string) []byte {
	t.Helper()
	source, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{name: content}
	for _, file := range source.File {
		if file.Name == name {
			continue
		}
		r, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		all, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		r.Close()
		files[file.Name] = string(all)
	}
	return zipOf(t, files)
}
