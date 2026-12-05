package lauda_test

// Changes that used to be saved as a file other programs cannot read, or read
// as something else.

import (
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/docx"
	"github.com/gtcesar/lauda/odt"
)

func TestSetStyleOverAttributesOfAnotherPrefix(t *testing.T) {
	word := docxWith(t, `<w:p><w:pPr><w:ind xmlns:alias="http://schemas.openxmlformats.org/wordprocessingml/2006/main" alias:left="567"/></w:pPr><w:r><w:t>x</w:t></w:r></w:p>`, "")
	fo := "urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0"
	open, err := odt.OpenBytes(zipOf(t, map[string]string{
		"mimetype":              "application/vnd.oasis.opendocument.text",
		"META-INF/manifest.xml": `<manifest/>`,
		"content.xml": `<office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" ` +
			`xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0" xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0" xmlns:fo="` + fo + `">` +
			`<office:automatic-styles><style:style style:name="P1" style:family="paragraph">` +
			`<style:paragraph-properties xmlns:alias="` + fo + `" alias:margin-left="1cm"/></style:style></office:automatic-styles>` +
			`<office:body><office:text><text:p text:style-name="P1">x</text:p></office:text></office:body></office:document-content>`,
	}))
	if err != nil {
		t.Fatal(err)
	}
	for name, doc := range map[string]lauda.Editor{"docx": word, "odt": open} {
		if err := paragraphOf(t, template(t, doc), "x").SetStyle(lauda.ParagraphStyle{IndentLeft: lauda.Cm(2)}); err != nil {
			t.Fatal(err)
		}
		xml := mainXML(t, doc)
		if name == "docx" {
			if strings.Contains(xml, `alias:left`) || !strings.Contains(xml, `w:left="1134"`) {
				t.Errorf("docx: %s", xml)
			}
			continue
		}
		// The style the paragraph had stays as it was; the new one has one indent.
		made := regexp.MustCompile(`<style:style [^>]*style:name="LP\d+".*?</style:style>`).FindString(xml)
		if strings.Contains(made, `alias:margin-left="`) || !strings.Contains(made, `fo:margin-left="2`) {
			t.Errorf("odt: %s", xml)
		}
	}
}

func TestHeadingStyleInAComment(t *testing.T) {
	doc, err := odt.New()
	if err != nil {
		t.Fatal(err)
	}
	body := template(t, doc)
	body.AddHeading(1, "Real")
	comment := body.AddText("x").AddComment("Ana").AddText("note")
	if err := comment.SetStyle(lauda.ParagraphStyle{Style: "Heading 1"}); err != nil {
		t.Fatal(err)
	}
	if blocks, err := comment.After(); err == nil {
		blocks.AddHeading(1, "again")
	}
	saveAndOpen(t, doc)
	xml := mainXML(t, doc)
	if note := regexp.MustCompile(`<office:annotation[ >].*</office:annotation>`).FindString(xml); strings.Contains(note, "<text:h") {
		t.Errorf("heading in a comment: %s", note)
	}
}

func TestRepeatKeepsTablesApart(t *testing.T) {
	table := func(c lauda.Container, text string) {
		c.AddTable().AddRow().AddCell(lauda.Cm(4)).AddText(text)
	}
	for _, times := range []int{0, 1, 3} {
		doc, err := docx.New()
		if err != nil {
			t.Fatal(err)
		}
		body := template(t, doc)
		table(body, "before")
		body.AddText("${a}")
		table(body, "item")
		body.AddText("${/a}")
		table(body, "after")
		if _, err := doc.RepeatBlock("a", times, nil); err != nil {
			t.Fatal(err)
		}
		if xml := mainXML(t, doc); strings.Contains(xml, "</w:tbl><w:tbl>") || strings.Contains(xml, "lauda:") {
			t.Errorf("%d times: %s", times, xml)
		}
		saveAndOpen(t, doc)
	}
}

// A text box written twice, for newer and for older programs.
func textBox(content string) string {
	box := `<w:txbxContent>` + content + `</w:txbxContent>`
	return `<w:p><w:r><mc:AlternateContent xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006">` +
		`<mc:Choice Requires="wps">` + box + `</mc:Choice><mc:Fallback>` + box + `</mc:Fallback></mc:AlternateContent></w:r></w:p>`
}

func TestContentRepeatedForOlderProgramsIsBuiltOnce(t *testing.T) {
	for _, how := range []string{"inline", "block"} {
		t.Run(how, func(t *testing.T) {
			doc := docxWith(t, textBox(`<w:p><w:r><w:t>${x}</w:t></w:r></w:p><w:p><w:r><w:t>${x}</w:t></w:r></w:p>`), "")
			calls := 0
			add := func(p lauda.Paragraph) {
				calls++
				p.AddText("made").AddBookmark("bm" + string(rune('0'+calls))).AddComment("Ana").AddText("note")
			}
			var n int
			var err error
			if how == "inline" {
				n, err = doc.SetInline("x", add)
			} else {
				n, err = doc.SetBlock("x", func(c lauda.Container) { add(c.AddParagraph()) })
			}
			if err != nil || n != 2 || calls != 2 {
				t.Fatalf("n %d, calls %d, %v", n, calls, err)
			}
			saveAndOpen(t, doc)
			xml := mainXML(t, doc)
			// Both versions show the content; marks and comments are in one.
			for wanted, count := range map[string]int{">made<": 4, "<w:bookmarkStart": 2, "<w:commentReference": 2, "${x}": 0} {
				if got := strings.Count(xml, wanted); got != count {
					t.Errorf("%s: %d, want %d in %s", wanted, got, count, xml)
				}
			}
			if comments, err := doc.Comments(); err != nil || len(comments) != 2 {
				t.Errorf("comments %v %v", comments, err)
			}
		})
	}
}

func TestRepeatedSectionsHaveTheirOwnNames(t *testing.T) {
	doc := odtWith(t, `<text:p>${a}</text:p><text:section text:name="Local"><text:p>x</text:p></text:section><text:p>${/a}</text:p>`)
	if _, err := doc.RepeatBlock("a", 3, nil); err != nil {
		t.Fatal(err)
	}
	names := regexp.MustCompile(`<text:section text:name="([^"]*)"`).FindAllStringSubmatch(mainXML(t, doc), -1)
	seen := map[string]bool{}
	for _, name := range names {
		seen[name[1]] = true
	}
	if len(names) != 3 || len(seen) != 3 {
		t.Errorf("names %v", names)
	}
}

func TestStyleNamedAsOneMadeByLauda(t *testing.T) {
	doc, err := odt.New()
	if err != nil {
		t.Fatal(err)
	}
	template(t, doc).AddParagraph(lauda.ParagraphStyle{IndentLeft: lauda.Cm(2)}).AddText("indented")
	if err := doc.DefineStyle(lauda.NamedStyle{Name: "LP1"}); err != nil {
		t.Fatal(err)
	}
	template(t, doc).AddParagraph(lauda.ParagraphStyle{Style: "LP1"}).AddText("named")
	opened := reopen(t, doc)
	p := paragraphOf(t, template(t, opened), "named")
	if got := p.Style(); got != "LP1" {
		t.Errorf("Style = %q: %s", got, mainXML(t, opened))
	}

	// The other way round: no style made later takes the name.
	other, err := odt.New()
	if err != nil {
		t.Fatal(err)
	}
	template(t, other).AddParagraph(lauda.ParagraphStyle{SpaceAfter: lauda.Pt(1)})
	if err := other.DefineStyle(lauda.NamedStyle{Name: "LP2"}); err != nil {
		t.Fatal(err)
	}
	template(t, other).AddParagraph(lauda.ParagraphStyle{IndentLeft: lauda.Cm(2)})
	if xml := mainXML(t, other); strings.Contains(xml, `style:name="LP2"`) {
		t.Errorf("name taken twice: %s", xml)
	}
}

func TestOnePartIsDeclaredOnce(t *testing.T) {
	doc, err := docx.OpenBytes(zipOf(t, map[string]string{
		"[Content_Types].xml": `<Types><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>` +
			`<Override PartName="/docProps/core.xml" ContentType="application/xml"/></Types>`,
		"_rels/.rels":       `<Relationships><Relationship Id="r1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`,
		"word/document.xml": `<w:document ` + wordNS + `><w:body/></w:document>`,
	}))
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.SetProperties(lauda.Properties{Title: "Hi"}); err != nil {
		t.Fatal(err)
	}
	types := part(t, doc, "[Content_Types].xml")
	if strings.Count(types, `PartName="/docProps/core.xml"`) != 1 || !strings.Contains(types, "core-properties") {
		t.Errorf("types: %s", types)
	}
}

func TestBlockInPlaceOfAParagraphWithABookmark(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			template(t, doc).AddText("${a}").AddBookmark("here")
			was := mainXML(t, doc)
			n, err := doc.SetBlock("a", func(c lauda.Container) { c.AddText("x") })
			if n != 0 || !errors.Is(err, lauda.ErrUnsupported) {
				t.Errorf("SetBlock = %d, %v", n, err)
			}
			if mainXML(t, doc) != was {
				t.Error("a refusal changed the content")
			}
		})
	}
	doc := docxWith(t, `<w:p><w:r><w:t>${a}</w:t></w:r><w:bookmarkStart w:id="0" w:name="_GoBack"/><w:bookmarkEnd w:id="0"/></w:p>`, "")
	if _, err := doc.SetBlock("a", func(c lauda.Container) { c.AddText("x") }); err != nil {
		t.Errorf("SetBlock = %v", err)
	}
}
