package lauda_test

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/docx"
)

func section(t *testing.T, doc *docx.Document) lauda.Section {
	t.Helper()
	s, err := doc.Section()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func header(t *testing.T, s lauda.Section, kind ...lauda.PageKind) lauda.Container {
	t.Helper()
	c, err := s.Header(kind...)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// saved writes the document and opens it again.
func saved(t *testing.T, doc *docx.Document) *docx.Document {
	t.Helper()
	var b bytes.Buffer
	if err := doc.Save(&b); err != nil {
		t.Fatal(err)
	}
	again, err := docx.OpenBytes(b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	return again
}

func TestPageSetup(t *testing.T) {
	doc, _ := blank(t)
	s := section(t, doc)
	s.SetPage(lauda.PageStyle{Orientation: lauda.Landscape, Margins: &lauda.Margins{Left: lauda.Cm(3)}, FirstNumber: 5})
	xml := part(t, doc, "word/document.xml")
	want := `<w:sectPr><w:pgSz w:w="16838" w:h="11906" w:orient="landscape"/>` +
		`<w:pgMar w:top="0" w:right="0" w:bottom="0" w:left="1701" w:header="567" w:footer="567" w:gutter="0"/>` +
		`<w:pgNumType w:start="5"/></w:sectPr>`
	if !strings.Contains(xml, want) {
		t.Error(xml)
	}

	// Another paper keeps the sheet lying down.
	s.SetPage(lauda.PageStyle{Size: lauda.A5})
	if xml := part(t, doc, "word/document.xml"); !strings.Contains(xml, `<w:pgSz w:w="11906" w:h="8391" w:orient="landscape"/>`) {
		t.Error(xml)
	}
	s.SetPage(lauda.PageStyle{Orientation: lauda.Portrait})
	if xml := part(t, doc, "word/document.xml"); !strings.Contains(xml, `<w:pgSz w:w="8391" w:h="11906"/>`) {
		t.Error(xml)
	}
}

func TestInvalidPageIsReportedOnSave(t *testing.T) {
	doc, _ := blank(t)
	section(t, doc).SetPage(lauda.PageStyle{Size: lauda.PaperSize{Width: lauda.Cm(10)}})
	if err := doc.Save(io.Discard); !errors.Is(err, lauda.ErrInvalidStyle) {
		t.Errorf("Save = %v", err)
	}
}

func TestHeaderAndFooterAreCreatedOnce(t *testing.T) {
	doc, body := blank(t)
	body.AddText("corpo")
	s := section(t, doc)
	header(t, s)
	header(t, s).AddText("topo ${cliente}")
	header(t, s).AddText("segunda linha")
	footer, err := s.Footer()
	if err != nil {
		t.Fatal(err)
	}
	footer.AddParagraph().AddText("Página ").AddPageNumber().AddText(" de ").AddPageCount()

	again := saved(t, doc)
	if got := part(t, again, "word/header1.xml"); strings.Count(got, "<w:p>") != 2 || strings.Contains(got, "<w:p/>") {
		t.Error(got)
	}
	foot := part(t, again, "word/footer1.xml")
	for _, want := range []string{` PAGE </w:instrText>`, ` NUMPAGES </w:instrText>`} {
		if !strings.Contains(foot, want) {
			t.Error(foot)
		}
	}
	if got, _ := again.ContentType("word/footer1.xml"); !strings.HasSuffix(got, "footer+xml") {
		t.Errorf("tipo = %q", got)
	}
	// The new header is read and filled like any other.
	if n := fill(t, again, map[string]string{"cliente": "Acme"}); n != 1 {
		t.Errorf("preenchidas = %d", n)
	}
	if got := text(t, again); !strings.HasPrefix(got, "topo Acme\nsegunda linha\ncorpo") {
		t.Errorf("texto = %q", got)
	}
}

func TestExistingHeaderReceivesContent(t *testing.T) {
	doc := docxWith(t, `<w:p/><w:sectPr xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">`+
		`<w:headerReference w:type="default" r:id="h1"/></w:sectPr>`, `<w:p><w:r><w:t>antigo</w:t></w:r></w:p>`)
	header(t, section(t, doc)).AddText("novo")
	if got := part(t, doc, "word/header1.xml"); !strings.Contains(got, "antigo") || !strings.Contains(got, "novo") {
		t.Error(got)
	}
}

func TestFirstAndEvenPages(t *testing.T) {
	doc, _ := blank(t)
	s := section(t, doc)
	header(t, s, lauda.FirstPage).AddText("capa")
	header(t, s, lauda.EvenPages).AddText("par")
	header(t, s).AddText("ímpar")

	again := saved(t, doc)
	xml := part(t, again, "word/document.xml")
	for _, want := range []string{`w:type="first"`, `w:type="even"`, `w:type="default"`, `<w:titlePg/>`} {
		if !strings.Contains(xml, want) {
			t.Errorf("falta %s em %s", want, xml)
		}
	}
	if got := part(t, again, "word/settings.xml"); !strings.Contains(got, "<w:evenAndOddHeaders/>") {
		t.Error(got)
	}
}

func TestNewSection(t *testing.T) {
	doc, body := blank(t)
	first := section(t, doc)
	header(t, first).AddText("topo")
	first.SetPage(lauda.PageStyle{FirstNumber: 3})
	body.AddText("um")

	second, err := doc.AddSection(lauda.PageStyle{Orientation: lauda.Landscape})
	if err != nil {
		t.Fatal(err)
	}
	// The body obtained before keeps writing at the end of the document.
	body.AddText("dois")

	xml := part(t, doc, "word/document.xml")
	one, two := strings.Index(xml, ">um<"), strings.Index(xml, ">dois<")
	end, final := strings.Index(xml, "</w:sectPr></w:pPr>"), strings.LastIndex(xml, "<w:sectPr>")
	if one < 0 || !(one-200 < end && end < two && two < final) {
		t.Fatal(xml)
	}
	last := xml[final:]
	if strings.Contains(last, "headerReference") || strings.Contains(last, "pgNumType") || !strings.Contains(last, "landscape") {
		t.Error(last)
	}

	// A Section obtained before still means the first pages.
	first.SetPage(lauda.PageStyle{Margins: &lauda.Margins{Left: lauda.Cm(4)}})
	xml = part(t, doc, "word/document.xml")
	if i := strings.Index(xml, `w:left="2268"`); i < 0 || i > strings.Index(xml, ">dois<") {
		t.Error(xml)
	}
	header(t, second).AddText("outro topo")
	all, err := doc.Sections()
	if err != nil || len(all) != 2 {
		t.Fatalf("seções = %d (%v)", len(all), err)
	}
	saved(t, doc)
}
