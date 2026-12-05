package lauda_test

// Both formats must behave alike, also after saving and opening again, and
// files written by other programs must be read as they are.

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/docx"
	"github.com/gtcesar/lauda/odt"
)

// saveOpen saves a document and opens the result, whatever it was opened from.
func saveOpen(t *testing.T, doc lauda.Editor) lauda.Editor {
	t.Helper()
	var b bytes.Buffer
	if err := doc.Save(&b); err != nil {
		t.Fatal(err)
	}
	var again lauda.Editor
	var err error
	if doc.Format() == lauda.DOCX {
		again, err = docx.OpenBytes(b.Bytes())
	} else {
		again, err = odt.OpenBytes(b.Bytes())
	}
	if err != nil {
		t.Fatal(err)
	}
	return again
}

func lastSection(t *testing.T, doc lauda.Editor) lauda.Section {
	t.Helper()
	s, err := doc.Section()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func headerOf(t *testing.T, s lauda.Section) lauda.Container {
	t.Helper()
	h, err := s.Header()
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// The header a new section shows until it asks for its own is the same before
// and after saving: asking for it gives an empty one.
func TestInheritedHeaderAfterReopening(t *testing.T) {
	formats(t, func(t *testing.T, doc lauda.Editor, _ func() lauda.Editor) {
		headerOf(t, lastSection(t, doc)).AddText("Inherited")
		body := bodyOf(t, doc)
		body.AddText("First")
		if _, err := doc.AddSection(); err != nil {
			t.Fatal(err)
		}
		body.AddText("Second")

		again := saveOpen(t, doc)
		headerOf(t, lastSection(t, again)).AddText("Custom")
		for range 2 {
			got := text(t, again)
			if strings.Count(got, "Inherited") != 1 || !strings.Contains(got, "Custom") {
				t.Errorf("text = %q", got)
			}
			// A header of its own is kept from then on.
			again = saveOpen(t, again)
			headerOf(t, lastSection(t, again))
		}
	})
}

func TestSectionAddedToAnEmptyDocument(t *testing.T) {
	formats(t, func(t *testing.T, doc lauda.Editor, _ func() lauda.Editor) {
		if _, err := doc.AddSection(lauda.PageStyle{Orientation: lauda.Landscape}); err != nil {
			t.Fatal(err)
		}
		bodyOf(t, doc).AddText("second")
		for _, d := range []lauda.Editor{doc, saveOpen(t, doc)} {
			if s, err := d.Sections(); err != nil || len(s) != 2 {
				t.Error(len(s), err)
			}
		}
	})
}

func TestReadingSectionsChangesNothing(t *testing.T) {
	doc := odtWith(t, `<text:p>a</text:p>`)
	before, parts := part(t, doc, "content.xml"), len(doc.Parts())
	if s, err := doc.Sections(); err != nil || len(s) != 1 {
		t.Fatal(len(s), err)
	}
	if _, err := doc.Section(); err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := doc.Save(&b); err != nil {
		t.Fatal(err)
	}
	if got := part(t, doc, "content.xml"); got != before || len(doc.Parts()) != parts {
		t.Error(doc.Parts(), got)
	}
	// The section obtained that way can still be changed.
	s, _ := doc.Section()
	s.SetPage(lauda.PageStyle{Orientation: lauda.Landscape})
	if err := doc.Save(io.Discard); err != nil || !strings.Contains(part(t, doc, "styles.xml"), "landscape") {
		t.Error(err)
	}

	word := docxWith(t, `<w:p/>`, `<w:p/>`)
	before = part(t, word, "word/document.xml")
	if s, err := word.Sections(); err != nil || len(s) != 1 {
		t.Fatal(len(s), err)
	}
	if err := word.Save(io.Discard); err != nil || part(t, word, "word/document.xml") != before {
		t.Error(err, part(t, word, "word/document.xml"))
	}
}

// A list or a table of contents that opens a section takes its page break.
func TestNoBlankLineBeforeAListInANewSection(t *testing.T) {
	formats(t, func(t *testing.T, doc lauda.Editor, _ func() lauda.Editor) {
		body := bodyOf(t, doc)
		body.AddText("one")
		if _, err := doc.AddSection(lauda.PageStyle{Orientation: lauda.Landscape}); err != nil {
			t.Fatal(err)
		}
		body.AddList().AddItem().AddText("item")
		again := saveOpen(t, doc)
		if got := text(t, again); got != "one\nitem" {
			t.Errorf("text = %q", got)
		}
		if s, err := again.Sections(); err != nil || len(s) != 2 {
			t.Error(len(s), err)
		}
		lastSection(t, again).SetPage(lauda.PageStyle{FirstNumber: 5})
		if err := again.Save(io.Discard); err != nil {
			t.Error(err)
		}
	})
}

func TestContentsThatOpenASectionInOdt(t *testing.T) {
	for _, style := range []lauda.TOCStyle{{Title: "Contents"}, {}} {
		doc, err := odt.New()
		if err != nil {
			t.Fatal(err)
		}
		body, _ := doc.Body()
		body.AddText("cover")
		s, err := doc.AddSection(lauda.PageStyle{Orientation: lauda.Landscape})
		if err != nil {
			t.Fatal(err)
		}
		body.AddTOC(style)
		body.AddHeading(1, "h")
		s.SetPage(lauda.PageStyle{FirstNumber: 3})
		// Saving twice keeps the same result.
		if err := doc.Save(io.Discard); err != nil {
			t.Fatal(err)
		}
		again := saveOpen(t, doc)
		got := part(t, again, "content.xml")
		if regexp.MustCompile(`<text:p [^>]*/><text:table-of-content`).MatchString(got) {
			t.Error("an empty paragraph stayed before the contents", got)
		}
		if sections, err := again.Sections(); err != nil || len(sections) != 2 {
			t.Error(len(sections), err)
		}
		first := regexp.MustCompile(`<text:index-body>.*?<text:p text:style-name="([^"]+)"`).FindStringSubmatch(got)
		if first == nil || !regexp.MustCompile(`style:name="`+first[1]+`"[^>]*style:master-page-name=`).MatchString(got) ||
			!strings.Contains(got, `style:page-number="3"`) {
			t.Error(first, got)
		}
	}
}

func TestResumedListsInOdt(t *testing.T) {
	doc, err := odt.New()
	if err != nil {
		t.Fatal(err)
	}
	body, _ := doc.Body()
	first := body.AddList(lauda.ListStyle{Kind: lauda.Numbers})
	first.AddItem().AddText("a1")
	second := body.AddList(lauda.ListStyle{Kind: lauda.Numbers, Start: 10})
	second.AddItem().AddText("b10")
	first.AddItem().AddText("a2")
	second.AddItem().AddText("b11")
	first.AddItem().AddText("a3")
	if err := doc.Save(io.Discard); err != nil {
		t.Fatal(err)
	}
	got := part(t, doc, "content.xml")
	ids := regexp.MustCompile(`xml:id="([^"]+)"`).FindAllStringSubmatch(got, -1)
	continued := regexp.MustCompile(`text:continue-list="([^"]+)"`).FindAllStringSubmatch(got, -1)
	if len(ids) != 3 || len(continued) != 3 || strings.Contains(got, "continue-numbering") {
		t.Fatal(got)
	}
	// a2 goes on from a1, b11 from b10 and a3 from a2.
	if continued[0][1] != ids[0][1] || continued[1][1] != ids[1][1] || continued[2][1] != ids[2][1] {
		t.Error(ids, continued)
	}
	// A list added after opening the file again does not repeat the ids.
	again := saveOpen(t, doc)
	more := bodyOf(t, again).AddList(lauda.ListStyle{Kind: lauda.Numbers})
	more.AddItem()
	bodyOf(t, again).AddText("x")
	more.AddItem()
	if err := again.Save(io.Discard); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, id := range regexp.MustCompile(`xml:id="([^"]+)"`).FindAllStringSubmatch(part(t, again, "content.xml"), -1) {
		if seen[id[1]] {
			t.Error("repeated id", id[1])
		}
		seen[id[1]] = true
	}
}

func TestAlignedTableWithoutWidthInOdt(t *testing.T) {
	doc, err := odt.New()
	if err != nil {
		t.Fatal(err)
	}
	body, _ := doc.Body()
	row := body.AddTable(lauda.TableStyle{Align: lauda.AlignCenter}).AddRow()
	row.AddCell(lauda.Cm(3))
	row.AddCell(lauda.Cm(2))
	if err := doc.Save(io.Discard); err != nil {
		t.Fatal(err)
	}
	got := part(t, doc, "content.xml")
	if !strings.Contains(got, `table:align="center"`) || !strings.Contains(got, `style:width="5`) {
		t.Error(got)
	}
}

// The tab to the page number uses the width of the section of the contents as
// it is when saving.
func TestContentsUseTheWidthWhenSaving(t *testing.T) {
	formats(t, func(t *testing.T, doc lauda.Editor, _ func() lauda.Editor) {
		body := bodyOf(t, doc)
		body.AddTOC()
		body.AddHeading(1, "h")
		first := lastSection(t, doc)
		first.SetPage(lauda.PageStyle{Orientation: lauda.Landscape})
		// A later section of another width does not count.
		if _, err := doc.AddSection(lauda.PageStyle{Orientation: lauda.Portrait}); err != nil {
			t.Fatal(err)
		}
		body.AddText("appendix")
		if err := doc.Save(io.Discard); err != nil {
			t.Fatal(err)
		}
		want := `w:pos="14570"` // A4 lying down, 297 mm less two margins of 20 mm
		if doc.Format() == lauda.ODT {
			want = `style:position="25.7`
		}
		if got := bodyPart(t, doc); !strings.Contains(got, want) {
			t.Errorf("missing %s in %s", want, got)
		}
	})
}

func TestCommentDateInAnotherTimeZone(t *testing.T) {
	local := time.Local
	defer func() { time.Local = local }()
	time.Local = time.FixedZone("test", -3*60*60)

	formats(t, func(t *testing.T, doc lauda.Editor, _ func() lauda.Editor) {
		bodyOf(t, doc).AddText("a").AddComment("x").AddText("y")
		comments, err := saveOpen(t, doc).Comments()
		if err != nil || len(comments) != 1 {
			t.Fatal(comments, err)
		}
		if d := time.Since(comments[0].Date); d < -time.Minute || d > time.Minute {
			t.Error("shifted by", d)
		}
	})
}

// Names of parts of a .docx do not tell upper from lower case.
func TestPartNamesInAnotherCase(t *testing.T) {
	doc, body := blank(t)
	body.AddHeading(1, "Title")
	var b bytes.Buffer
	if err := doc.Save(&b); err != nil {
		t.Fatal(err)
	}
	source, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil {
		t.Fatal(err)
	}
	renamed := map[string]string{}
	for _, file := range source.File {
		r, _ := file.Open()
		data, _ := io.ReadAll(r)
		name := file.Name
		if strings.HasPrefix(name, "word/") && !strings.Contains(name, "_rels") {
			name = "Word/" + strings.ToUpper(name[5:6]) + name[6:]
		}
		renamed[name] = string(data)
	}
	again, err := docx.OpenBytes(zipOf(t, renamed))
	if err != nil {
		t.Fatal(err)
	}
	if got := text(t, again); got != "Title" {
		t.Errorf("text = %q", got)
	}
	content, _ := again.Body()
	content.AddHeading(1, "More").AddFootnote().AddText("n")
	if err := again.SetDefaultText(lauda.TextStyle{Size: 12}); err != nil {
		t.Fatal(err)
	}
	reopened := saveOpen(t, again)
	if got := text(t, reopened); !strings.Contains(got, "Title\nMore") {
		t.Errorf("text = %q", got)
	}
	seen := map[string]bool{}
	for _, name := range reopened.Parts() {
		if seen[strings.ToLower(name)] {
			t.Error("two parts", name)
		}
		seen[strings.ToLower(name)] = true
	}
}

const compatibility = `xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006"`

// both writes the same content for new and for old programs.
func both(content string) string {
	return `<mc:AlternateContent ` + compatibility + `><mc:Choice Requires="wps">` + content +
		`</mc:Choice><mc:Fallback>` + content + `</mc:Fallback></mc:AlternateContent>`
}

func TestFallbackContentIsNotReadTwice(t *testing.T) {
	doc := docxWith(t, `<w:p>`+both(`<w:r><w:t>once ${v}</w:t></w:r>`)+`</w:p>`+
		`<w:p><w:r>`+both(`<w:drawing><w:txbxContent><w:p><w:ins w:id="1" w:author="a"><w:r><w:t>new</w:t></w:r></w:ins>`+
		`<w:sdt><w:sdtPr><w:tag w:val="c"/><w:text/></w:sdtPr><w:sdtContent><w:r><w:t>old</w:t></w:r></w:sdtContent></w:sdt></w:p></w:txbxContent></w:drawing>`)+
		`</w:r></w:p>`, `<w:p/>`)

	if got := text(t, doc); strings.Count(got, "once") != 1 || strings.Count(got, "new") != 1 {
		t.Errorf("text = %q", got)
	}
	if n := fill(t, doc, map[string]string{"v": "filled"}); n != 1 {
		t.Error("filled", n)
	}
	if controls, err := doc.Controls(); err != nil || len(controls) != 1 {
		t.Error(controls, err)
	}
	if n, err := doc.SetControl("c", "fresh"); err != nil || n != 1 {
		t.Error(n, err)
	}
	// Both copies are filled, so old programs show the same.
	got := part(t, doc, "word/document.xml")
	if strings.Count(got, "once filled") != 2 || strings.Count(got, ">fresh<") != 2 || strings.Contains(got, ">old<") {
		t.Error(got)
	}
	if changes, err := doc.Changes(); err != nil || len(changes) != 1 {
		t.Error(changes, err)
	}
	if n, err := doc.AcceptChanges(); err != nil || n != 1 {
		t.Error(n, err)
	}
	if got := part(t, doc, "word/document.xml"); strings.Contains(got, "<w:ins") {
		t.Error(got)
	}
}

func TestRejectingAChangeOfNumbering(t *testing.T) {
	doc := docxWith(t, `<w:p><w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="1"/><w:numberingChange w:id="1" w:author="a" w:original="%1."/></w:numPr></w:pPr></w:p>`, `<w:p/>`)
	before := part(t, doc, "word/document.xml")
	if n, err := doc.RejectChanges(); n != 0 || !errors.Is(err, lauda.ErrUnsupported) {
		t.Error(n, err)
	}
	if got := part(t, doc, "word/document.xml"); got != before {
		t.Error(got)
	}
	if n, err := doc.AcceptChanges(); n != 1 || err != nil {
		t.Error(n, err)
	}
}

func TestBookmarksThatDifferOnlyInCase(t *testing.T) {
	refused(t, lauda.ErrInvalidReference, func(_ lauda.Editor, body lauda.Container) {
		body.AddText("a").AddBookmark("Intro").AddBookmark("intro")
	})
}

func TestMergedCellsKeepTheBackground(t *testing.T) {
	doc, body := blank(t)
	table := body.AddTable()
	row := table.AddRow()
	row.AddCell(lauda.Cm(3), lauda.CellStyle{RowSpan: 3, Background: "BBDEFB"})
	row.AddCell(lauda.Cm(3))
	table.AddRow().AddCell(lauda.Cm(3))
	table.AddRow().AddCell(lauda.Cm(3))
	if err := doc.Save(io.Discard); err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(bodyXML(t, doc), `w:fill="BBDEFB"`); got != 3 {
		t.Error("cells with the color:", got)
	}
}

func TestInsertionsWithSpacesAndTabsInOdt(t *testing.T) {
	doc := odtWith(t, odtChanges([]string{"a"},
		`<text:p><text:change-start text:change-id="a"/>a<text:s text:c="3"/>b<text:tab/>c<text:line-break/>d<text:change-end text:change-id="a"/></text:p>`))
	changes, err := doc.Changes()
	if err != nil || len(changes) != 1 {
		t.Fatal(changes, err)
	}
	if got := changes[0].Text; strings.TrimPrefix(got, "\n") != "a   b\tc\nd" {
		t.Errorf("text = %q", got)
	}
}

func TestManySpacesInOdt(t *testing.T) {
	doc := odtWith(t, `<text:p>a<text:s text:c="5000"/>b</text:p>`)
	if got := text(t, doc); len(got) != 5002 {
		t.Error(len(got))
	}
	// Beyond any real document it is an error, not a shorter text.
	doc = odtWith(t, `<text:p><text:s text:c="900000"/><text:s text:c="900000"/></text:p>`)
	if _, err := doc.Text(); !errors.Is(err, lauda.ErrTooLarge) {
		t.Error(err)
	}
	doc = odtWith(t, `<text:p><text:s text:c="99999999999999999999"/></text:p>`)
	if _, err := doc.Text(); !errors.Is(err, lauda.ErrTooLarge) {
		t.Error(err)
	}
}
