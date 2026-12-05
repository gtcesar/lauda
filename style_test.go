package lauda_test

import (
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/gtcesar/lauda"
)

func TestDefineAndUseStyles(t *testing.T) {
	doc, body := blank(t)
	if err := doc.DefineStyle(lauda.NamedStyle{
		Name: "Report text", Next: "Report text",
		Paragraph: lauda.ParagraphStyle{Align: lauda.AlignJustify},
		Text:      lauda.TextStyle{Font: "Arial", Size: 12},
	}); err != nil {
		t.Fatal(err)
	}
	if err := doc.DefineStyle(lauda.NamedStyle{Name: "Alert", Character: true, Text: lauda.TextStyle{Color: "C62828"}}); err != nil {
		t.Fatal(err)
	}
	body.AddParagraph(lauda.ParagraphStyle{Style: "report text"}).
		AddText("a").AddText("b", lauda.TextStyle{Style: "Alert"})

	again := saved(t, doc)
	xml := part(t, again, "word/styles.xml")
	want := `<w:style w:type="paragraph" w:styleId="Reporttext"><w:name w:val="Report text"/><w:basedOn w:val="Normal"/>` +
		`<w:next w:val="Reporttext"/><w:qFormat/><w:pPr><w:jc w:val="both"/></w:pPr>`
	if !strings.Contains(xml, want) {
		t.Error(xml)
	}
	got := part(t, again, "word/document.xml")
	if !strings.Contains(got, `<w:pStyle w:val="Reporttext"/>`) || !strings.Contains(got, `<w:rStyle w:val="Alert"/>`) {
		t.Error(got)
	}
	styles, err := again.Styles()
	if err != nil || len(styles) != 3 {
		t.Errorf("styles = %v (%v)", styles, err)
	}
}

func TestRedefiningAStyleKeepsItsID(t *testing.T) {
	doc, _ := blank(t)
	for _, size := range []float64{12, 20} {
		if err := doc.DefineStyle(lauda.NamedStyle{Name: "Normal", Text: lauda.TextStyle{Size: size}}); err != nil {
			t.Fatal(err)
		}
	}
	xml := part(t, doc, "word/styles.xml")
	if strings.Count(xml, `w:styleId="Normal"`) != 1 || !strings.Contains(xml, `w:default="1"`) ||
		!strings.Contains(xml, `<w:sz w:val="40"/>`) || strings.Contains(xml, "basedOn") {
		t.Error(xml)
	}
}

func TestUnknownStyle(t *testing.T) {
	doc, body := blank(t)
	body.AddParagraph(lauda.ParagraphStyle{Style: "does not exist"})
	if err := doc.Save(io.Discard); !errors.Is(err, lauda.ErrUnknownStyle) {
		t.Errorf("Save = %v", err)
	}
}

func TestStylesPartIsCreatedWhenMissing(t *testing.T) {
	doc := docxWith(t, `<w:p/>`, `<w:p/>`)
	if err := doc.DefineStyle(lauda.NamedStyle{Name: "My"}); err != nil {
		t.Fatal(err)
	}
	if styles, err := doc.Styles(); err != nil || len(styles) != 1 || styles[0].Name != "My" {
		t.Errorf("styles = %v (%v)", styles, err)
	}
}

func TestHeadingsCreateTheirStyleOnce(t *testing.T) {
	doc, body := blank(t)
	body.AddHeading(1, "One")
	body.AddHeading(1, "Two")
	body.AddHeading(2, "Three")
	again := saved(t, doc)
	xml := part(t, again, "word/styles.xml")
	if strings.Count(xml, `w:val="heading 1"`) != 1 || !strings.Contains(xml, `<w:outlineLvl w:val="1"/>`) {
		t.Error(xml)
	}
	if got := part(t, again, "word/document.xml"); strings.Count(got, `<w:pStyle w:val="heading1"/>`) != 2 {
		t.Error(got)
	}
}

func TestDefaultText(t *testing.T) {
	doc, _ := blank(t)
	if err := doc.SetDefaultText(lauda.TextStyle{Font: "Arial", Size: 12, Italic: true}); err != nil {
		t.Fatal(err)
	}
	want := `<w:rPr><w:rFonts w:ascii="Arial" w:hAnsi="Arial" w:eastAsia="Arial" w:cs="Arial"/><w:i/><w:iCs/><w:sz w:val="24"/><w:szCs w:val="24"/></w:rPr>`
	if got := part(t, doc, "word/styles.xml"); !strings.Contains(got, want) {
		t.Error(got)
	}
}

func TestListsCountOnTheirOwn(t *testing.T) {
	doc, body := blank(t)
	numbers := body.AddList(lauda.ListStyle{Kind: lauda.Numbers, Start: 3})
	numbers.AddItem().AddText("a")
	numbers.AddItem(1).AddText("b")
	body.AddList().AddItem().AddText("c")
	body.AddList() // a list without items leaves nothing behind

	again := saved(t, doc)
	xml := part(t, again, "word/numbering.xml")
	if strings.Count(xml, "<w:abstractNum ") != 2 || strings.Count(xml, "<w:num ") != 2 ||
		strings.LastIndex(xml, "<w:abstractNum ") > strings.Index(xml, "<w:num ") || !strings.Contains(xml, `<w:start w:val="3"/>`) {
		t.Error(xml)
	}
	got := part(t, again, "word/document.xml")
	for _, want := range []string{
		`<w:numPr><w:ilvl w:val="0"/><w:numId w:val="1"/></w:numPr>`,
		`<w:numPr><w:ilvl w:val="1"/><w:numId w:val="1"/></w:numPr>`,
		`<w:numPr><w:ilvl w:val="0"/><w:numId w:val="2"/></w:numPr>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s", want)
		}
	}
}

// A built in heading reads the same in both formats, however a .docx names it.
func TestNameOfHeadings(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			body := template(t, doc)
			made := body.AddHeading(1, "One")
			if err := doc.DefineStyle(lauda.NamedStyle{Name: "Heading 2", Level: 2}); err != nil {
				t.Fatal(err)
			}
			defined := body.AddParagraph(lauda.ParagraphStyle{Style: "heading 2"}).AddText("Two")
			for want, p := range map[string]lauda.Paragraph{"Heading 1": made, "Heading 2": defined} {
				if got := p.Style(); got != want {
					t.Errorf("Style = %q, want %q", got, want)
				}
			}
			styles, err := doc.Styles()
			if err != nil {
				t.Fatal(err)
			}
			var names []string
			for _, s := range styles {
				names = append(names, s.Name)
			}
			for _, want := range []string{"Heading 1", "Heading 2"} {
				if !slices.Contains(names, want) {
					t.Errorf("Styles = %q, no %q", names, want)
				}
			}
			// Word knows its own headings by these names.
			if name == "docx" {
				xml := part(t, doc, "word/styles.xml")
				for _, want := range []string{`w:val="heading 1"`, `w:val="heading 2"`} {
					if !strings.Contains(xml, want) {
						t.Errorf("no %s", want)
					}
				}
			}
		})
	}
}
