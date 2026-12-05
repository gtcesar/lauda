package lauda_test

// What is added beside a block stays in the section of that block.

import (
	"regexp"
	"strings"
	"testing"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/odt"
)

var (
	masterStyle = regexp.MustCompile(`<style:style [^>]*>`)
	styleName   = regexp.MustCompile(`style:name="([^"]*)"`)
	hasMaster   = regexp.MustCompile(`style:master-page-name="[^"]+"`)
)

// sectionBreak returns where the second section starts in the main part, and
// fails unless there is exactly one place.
func sectionBreak(t *testing.T, doc lauda.Editor) (xml string, at int) {
	t.Helper()
	xml = mainXML(t, doc)
	if doc.Format() == lauda.DOCX {
		if n := strings.Count(xml, "<w:sectPr"); n != 2 {
			t.Fatalf("%d sections: %s", n, xml)
		}
		// The first section ends with the paragraph that describes it.
		start := strings.Index(xml, "<w:sectPr")
		return xml, start + strings.Index(xml[start:], "</w:p>")
	}
	body := strings.Index(xml, "<office:body")
	var found []int
	for _, tag := range masterStyle.FindAllString(xml[:body], -1) {
		if !hasMaster.MatchString(tag) {
			continue
		}
		name := styleName.FindStringSubmatch(tag)[1]
		use := regexp.MustCompile(`<[^<>]*(text|table):style-name="` + name + `"[^<>]*>`)
		for _, place := range use.FindAllStringIndex(xml[body:], -1) {
			found = append(found, body+place[0])
		}
	}
	if len(found) != 1 {
		t.Fatalf("%d starts of section: %s", len(found), xml)
	}
	return xml, found[0]
}

// inSections checks the section of each text.
func inSections(t *testing.T, doc lauda.Editor, want map[string]int) {
	t.Helper()
	xml, at := sectionBreak(t, doc)
	for text, section := range want {
		position := strings.Index(xml, ">"+text+"<")
		if position < 0 {
			t.Errorf("no %q: %s", text, xml)
			continue
		}
		got := 1
		if position > at {
			got = 2
		}
		if got != section {
			t.Errorf("%q in section %d, want %d: %s", text, got, section, xml)
		}
	}
}

// twoSections has "one" at the end of the first section and "two" at the start
// of the second one.
func twoSections(t *testing.T, doc lauda.Editor) lauda.Editor {
	t.Helper()
	template(t, doc).AddText("one")
	if _, err := doc.AddSection(lauda.PageStyle{Orientation: lauda.Landscape}); err != nil {
		t.Fatal(err)
	}
	template(t, doc).AddText("two")
	return reopen(t, doc)
}

func TestBesideTheEndOfASection(t *testing.T) {
	cases := map[string]struct {
		add  func(t *testing.T, one, two lauda.Paragraph)
		want map[string]int
	}{
		"after": {func(t *testing.T, one, _ lauda.Paragraph) {
			place := after(t, one)
			place.AddText("a")
			place.AddText("b")
		}, map[string]int{"one": 1, "a": 1, "b": 1, "two": 2}},
		"before": {func(t *testing.T, _, two lauda.Paragraph) {
			place := before(t, two)
			place.AddText("a")
			place.AddText("b")
		}, map[string]int{"one": 1, "a": 2, "b": 2, "two": 2}},
		"table after": {func(t *testing.T, one, _ lauda.Paragraph) {
			oneCell(after(t, one), "a")
		}, map[string]int{"one": 1, "a": 1, "two": 2}},
		"tables and text after": {func(t *testing.T, one, _ lauda.Paragraph) {
			place := after(t, one)
			oneCell(place, "a")
			oneCell(place, "b")
			place.AddText("c")
			place.AddText("d")
			oneCell(place, "e")
		}, map[string]int{"one": 1, "a": 1, "b": 1, "c": 1, "d": 1, "e": 1, "two": 2}},
		"table before": {func(t *testing.T, _, two lauda.Paragraph) {
			place := before(t, two)
			oneCell(place, "a")
			place.AddText("b")
		}, map[string]int{"one": 1, "a": 2, "b": 2, "two": 2}},
	}
	for name, original := range blankEditors(t) {
		for what, c := range cases {
			t.Run(name+" "+what, func(t *testing.T) {
				var saved lauda.Editor = reopen(t, original)
				doc := twoSections(t, saved)
				body := template(t, doc)
				c.add(t, paragraphOf(t, body, "one"), paragraphOf(t, body, "two"))
				doc = reopen(t, doc)
				inSections(t, doc, c.want)
				sections, err := doc.Sections()
				if err != nil || len(sections) != 2 {
					t.Errorf("%d sections, %v", len(sections), err)
				}
			})
		}
	}
}

func TestBeforeATableThatStartsASection(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			template(t, doc).AddText("one")
			if _, err := doc.AddSection(); err != nil {
				t.Fatal(err)
			}
			oneCell(template(t, doc), "cell")
			doc = reopen(t, doc)
			before(t, tableIn(t, template(t, doc))).AddText("a")
			inSections(t, reopen(t, doc), map[string]int{"one": 1, "a": 2, "cell": 2})
		})
	}
}

func TestBeforeAListThatStartsASection(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			template(t, doc).AddText("one")
			if _, err := doc.AddSection(); err != nil {
				t.Fatal(err)
			}
			template(t, doc).AddList().AddItem().AddText("item")
			doc = reopen(t, doc)
			before(t, paragraphOf(t, template(t, doc), "item")).AddText("a")
			inSections(t, reopen(t, doc), map[string]int{"one": 1, "a": 2, "item": 2})
		})
	}
}

func TestFirstNumberStaysAtTheStartOfTheSection(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			template(t, doc).AddText("one")
			section, err := doc.AddSection()
			if err != nil {
				t.Fatal(err)
			}
			template(t, doc).AddText("two")
			section.SetPage(lauda.PageStyle{FirstNumber: 7})
			doc = reopen(t, doc)
			before(t, paragraphOf(t, template(t, doc), "two")).AddText("a")
			doc = reopen(t, doc)
			inSections(t, doc, map[string]int{"one": 1, "a": 2, "two": 2})
			// The number goes with the start of the section, once.
			xml := mainXML(t, doc)
			if name == "odt" {
				start := xml[strings.Index(xml, "<office:body"):]
				tag := start[:strings.Index(start, ">a<")]
				style := styleName.FindStringSubmatch(`style:name="` + tag[strings.LastIndex(tag, `text:style-name="`)+len(`text:style-name="`):])[1]
				own := regexp.MustCompile(`<style:style [^>]*style:name="` + style + `".*?</style:style>`).FindString(xml)
				if !strings.Contains(own, `style:page-number="7"`) {
					t.Errorf("number lost: %s", xml)
				}
			} else if n := strings.Count(xml, `w:start="7"`); n != 1 {
				t.Errorf("number: %s", xml)
			}
		})
	}
}

// The empty paragraph that waits for the first block of a new section.
func TestBeforeTheStartOfAnEmptySection(t *testing.T) {
	doc := blankEditors(t)["odt"]
	body := template(t, doc)
	body.AddText("one")
	if _, err := doc.AddSection(); err != nil {
		t.Fatal(err)
	}
	blocks := body.Blocks()
	before(t, blocks[len(blocks)-1]).AddText("a")
	body.AddText("b")
	inSections(t, reopen(t, doc), map[string]int{"one": 1, "a": 2, "b": 2})
}

// A named style may start the section, as LibreOffice allows.
func TestBeforeANamedStyleThatStartsASection(t *testing.T) {
	const style = `xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0"`
	const text = `xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"`
	const office = `xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"`
	doc, err := odt.OpenBytes(zipOf(t, map[string]string{
		"mimetype":              "application/vnd.oasis.opendocument.text",
		"META-INF/manifest.xml": `<manifest/>`,
		"styles.xml": `<office:document-styles ` + office + ` ` + style + `><office:styles>` +
			`<style:style style:name="Start" style:family="paragraph" style:master-page-name="Wide"/>` +
			`</office:styles></office:document-styles>`,
		"content.xml": `<office:document-content ` + office + ` ` + style + ` ` + text + `><office:body><office:text>` +
			`<text:p>one</text:p><text:p text:style-name="Start">two</text:p></office:text></office:body></office:document-content>`,
	}))
	if err != nil {
		t.Fatal(err)
	}
	before(t, paragraphOf(t, template(t, doc), "two")).AddText("a")
	inSections(t, doc, map[string]int{"one": 1, "a": 2, "two": 2})
	// The paragraph that had the break says it starts no page.
	if xml := mainXML(t, doc); !strings.Contains(xml, `style:master-page-name=""`) {
		t.Errorf("the named style still breaks: %s", xml)
	}
}
