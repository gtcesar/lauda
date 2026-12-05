package lauda_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/odt"
)

func has(t *testing.T, xml string, wanted ...string) {
	t.Helper()
	for _, want := range wanted {
		if !strings.Contains(xml, want) {
			t.Errorf("missing %s in %s", want, xml)
		}
	}
}

var report = lauda.ParagraphStyle{
	IndentLeft:      lauda.Cm(2),
	IndentRight:     lauda.Cm(1),
	IndentFirstLine: lauda.Cm(-1),
	LineSpacing:     1.5,
	Tabs: []lauda.Tab{
		{Position: lauda.Cm(12), Align: lauda.TabDecimal, Separator: ','},
		{Position: lauda.Cm(5), Leader: lauda.LeaderDots},
	},
	Borders:    lauda.Borders{Top: lauda.Border{Width: lauda.Pt(1.5), Color: "ff0000"}, Left: lauda.Border{Color: "0000FF"}, Bottom: lauda.Border{None: true}},
	Background: "EEEEEE",
}

var wantedReport = map[lauda.Format][]string{
	lauda.DOCX: {
		`<w:pBdr><w:top w:val="single" w:sz="12" w:space="1" w:color="FF0000"/><w:left w:val="single" w:sz="4" w:space="4" w:color="0000FF"/><w:bottom w:val="nil"/></w:pBdr>`,
		`<w:shd w:val="clear" w:color="auto" w:fill="EEEEEE"/>`,
		`<w:tabs><w:tab w:val="left" w:leader="dot" w:pos="2835"/><w:tab w:val="decimal" w:pos="6803"/></w:tabs>`,
		`<w:spacing w:line="360" w:lineRule="auto"/>`,
		`<w:ind w:left="1134" w:right="567" w:hanging="567"/>`,
	},
	// Tab stops are counted from the indent of 2 cm.
	lauda.ODT: {
		`fo:margin-left="2cm"`, `fo:margin-right="1cm"`, `fo:text-indent="-1cm"`, `fo:line-height="150%"`,
		`fo:border-top="1.5pt solid #FF0000"`, `fo:border-left="0.5pt solid #0000FF"`, `fo:border-bottom="none"`,
		`fo:background-color="#EEEEEE"`,
		`<style:tab-stops><style:tab-stop style:position="3cm" style:leader-style="dotted" style:leader-text="."/><style:tab-stop style:position="10cm" style:type="char" style:char=","/></style:tab-stops>`,
	},
}

func TestParagraphFormats(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			template(t, doc).AddParagraph(report).AddText("a\tb")
			has(t, mainXML(t, reopen(t, doc)), wantedReport[doc.Format()]...)
		})
	}
}

func TestParagraphFormatsInStyles(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			if err := doc.DefineStyle(lauda.NamedStyle{Name: "Report", Paragraph: report}); err != nil {
				t.Fatal(err)
			}
			// The indent of the named style counts for the tabs of the paragraph.
			template(t, doc).AddParagraph(lauda.ParagraphStyle{Style: "Report", Tabs: []lauda.Tab{{Position: lauda.Cm(8)}}})
			styles := "word/styles.xml"
			if doc.Format() == lauda.ODT {
				styles = "styles.xml"
			}
			doc = reopen(t, doc)
			has(t, part(t, doc, styles), wantedReport[doc.Format()]...)
			if doc.Format() == lauda.ODT {
				has(t, mainXML(t, doc), `style:position="6cm"`)
			}
		})
	}
}

// SetStyle changes what it is told and leaves the rest of the paragraph.
func TestParagraphFormatsChanged(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			p := template(t, doc).AddParagraph(report)
			p.AddText("x")
			err := p.SetStyle(lauda.ParagraphStyle{
				IndentFirstLine: lauda.Cm(1),
				Borders:         lauda.Borders{Left: lauda.Border{None: true}, Right: lauda.Border{Width: lauda.Pt(2)}},
				Tabs:            []lauda.Tab{{Position: lauda.Cm(7), Align: lauda.TabRight}},
			})
			if err != nil {
				t.Fatal(err)
			}
			xml := mainXML(t, reopen(t, doc))
			if doc.Format() == lauda.DOCX {
				has(t, xml,
					`<w:pBdr><w:top w:val="single" w:sz="12" w:space="1" w:color="FF0000"/><w:left w:val="nil"/><w:bottom w:val="nil"/><w:right w:val="single" w:sz="16" w:space="4" w:color="auto"/></w:pBdr>`,
					`<w:tabs><w:tab w:val="right" w:pos="3969"/></w:tabs>`,
					`<w:spacing w:line="360" w:lineRule="auto"/>`,
					`<w:ind w:left="1134" w:right="567" w:firstLine="567"/>`)
				return
			}
			start := strings.LastIndex(xml, "<style:style")
			own := xml[start : start+strings.Index(xml[start:], "</style:style>")]
			has(t, own, `fo:text-indent="1cm"`, `fo:line-height="150%"`, `fo:margin-left="2cm"`,
				`fo:border-top="1.5pt solid #FF0000"`, `fo:border-left="none"`, `fo:border-right="2pt solid #000000"`,
				`<style:tab-stops><style:tab-stop style:position="5cm" style:type="right"/></style:tab-stops>`)
			if strings.Count(own, "<style:tab-stops>") != 1 {
				t.Errorf("tab stops: %s", own)
			}
		})
	}
}

func TestParagraphFormatsRefused(t *testing.T) {
	for _, style := range []lauda.ParagraphStyle{
		{LineSpacing: -1},
		{LineSpacing: 200},
		{Tabs: []lauda.Tab{{Align: lauda.TabRight}}},
		{Tabs: []lauda.Tab{{Position: lauda.Cm(1), Align: 9}}},
		{Tabs: []lauda.Tab{{Position: lauda.Cm(1), Leader: 9}}},
		{Borders: lauda.AllBorders(lauda.Border{Width: lauda.Pt(20)})},
		{Borders: lauda.Borders{Top: lauda.Border{Color: "red"}}},
		{Borders: lauda.Borders{Top: lauda.Border{None: true, Width: lauda.Pt(1)}}},
		{Background: "yellow"},
		{NoSpaceBefore: true, SpaceBefore: lauda.Pt(1)},
		{NoSpaceAfter: true, SpaceAfter: lauda.Pt(1)},
	} {
		for name, doc := range blankEditors(t) {
			template(t, doc).AddParagraph(style)
			if err := doc.Save(discard{}); !errors.Is(err, lauda.ErrInvalidStyle) {
				t.Errorf("%s %+v: %v", name, style, err)
			}
		}
	}
}

// What the document already has that would win over the new value goes away.
func TestParagraphFormatsOverDocument(t *testing.T) {
	word := docxWith(t, `<w:p><w:pPr><w:pBdr><w:start w:val="single"/></w:pBdr><w:ind w:end="100" w:hanging="200"/></w:pPr></w:p>`, "")
	open, err := odt.OpenBytes(zipOf(t, map[string]string{
		"mimetype":              "application/vnd.oasis.opendocument.text",
		"META-INF/manifest.xml": `<manifest/>`,
		"content.xml": `<office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0" xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0" xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0">` +
			`<office:automatic-styles><style:style style:name="P1" style:family="paragraph"><style:paragraph-properties fo:border="1pt solid #000000" style:line-height-at-least="1cm"/></style:style></office:automatic-styles>` +
			`<office:body><office:text><text:p text:style-name="P1">x</text:p></office:text></office:body></office:document-content>`,
	}))
	if err != nil {
		t.Fatal(err)
	}
	change := lauda.ParagraphStyle{IndentRight: lauda.Cm(1), IndentFirstLine: lauda.Cm(1), LineSpacing: 2,
		Borders: lauda.Borders{Left: lauda.Border{None: true}}}
	for _, doc := range []lauda.Editor{word, open} {
		body, err := doc.Body()
		if err != nil {
			t.Fatal(err)
		}
		if err := body.Blocks()[0].(lauda.Paragraph).SetStyle(change); err != nil {
			t.Fatal(err)
		}
	}
	has(t, part(t, word, "word/document.xml"), `<w:pBdr><w:left w:val="nil"/></w:pBdr>`, `<w:ind w:right="567" w:firstLine="567"/>`)

	xml := part(t, open, "content.xml")
	start := strings.LastIndex(xml, "<style:style")
	own := xml[start:]
	has(t, own, `fo:border-left="none"`, `fo:border-top="1pt solid #000000"`, `fo:border-right="1pt solid #000000"`, `fo:line-height="200%"`)
	if strings.Contains(own[:strings.Index(own, "</style:style>")], "fo:border=") || strings.Contains(own[:strings.Index(own, "</style:style>")], "line-height-at-least") {
		t.Errorf("own style: %s", own)
	}
}

// Some documents count tab positions from the margin, not from the indent.
func TestTabsFromMargin(t *testing.T) {
	doc, err := odt.OpenBytes(zipOf(t, map[string]string{
		"mimetype":              "application/vnd.oasis.opendocument.text",
		"META-INF/manifest.xml": `<manifest/>`,
		"content.xml": `<office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0" xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0" xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0">` +
			`<office:body><office:text></office:text></office:body></office:document-content>`,
		"settings.xml": `<office:document-settings xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:config="urn:oasis:names:tc:opendocument:xmlns:config:1.0"><office:settings><config:config-item-set config:name="ooo:configuration-settings"><config:config-item config:name="TabsRelativeToIndent" config:type="boolean">false</config:config-item></config:config-item-set></office:settings></office:document-settings>`,
	}))
	if err != nil {
		t.Fatal(err)
	}
	template(t, doc).AddParagraph(lauda.ParagraphStyle{IndentLeft: lauda.Cm(2), Tabs: []lauda.Tab{{Position: lauda.Cm(5)}}})
	has(t, part(t, doc, "content.xml"), `style:position="5cm"`)
}

func TestParagraphKeeping(t *testing.T) {
	keep := lauda.ParagraphStyle{KeepLines: true, WidowControl: true, ContextualSpacing: true}
	wanted := map[lauda.Format][]string{
		lauda.DOCX: {`<w:keepLines/>`, `<w:widowControl/>`, `<w:contextualSpacing/>`},
		lauda.ODT:  {`fo:keep-together="always"`, `fo:widows="2"`, `fo:orphans="2"`, `style:contextual-spacing="true"`},
	}
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			template(t, doc).AddParagraph(keep).AddText("added")
			changed := template(t, doc).AddParagraph(lauda.ParagraphStyle{Align: lauda.AlignCenter})
			changed.AddText("changed")
			if err := changed.SetStyle(keep); err != nil {
				t.Fatal(err)
			}
			xml := mainXML(t, reopen(t, doc))
			has(t, xml, wanted[doc.Format()]...)
			for _, want := range wanted[doc.Format()] {
				if doc.Format() == lauda.DOCX && strings.Count(xml, want) != 2 {
					t.Errorf("%s: %s", want, xml)
				}
			}
		})
	}
}

// Zero is not "inherit": it takes away the space a style would give, wherever
// the paragraph is written or changed.
func TestParagraphWithoutSpace(t *testing.T) {
	none := lauda.ParagraphStyle{NoSpaceBefore: true, NoSpaceAfter: true}
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			wanted := []string{`w:before="0"`, `w:after="0"`}
			styles := "word/styles.xml"
			if doc.Format() == lauda.ODT {
				wanted = []string{`fo:margin-top="0cm"`, `fo:margin-bottom="0cm"`}
				styles = "styles.xml"
			}
			if err := doc.DefineStyle(lauda.NamedStyle{Name: "Tight", Paragraph: none}); err != nil {
				t.Fatal(err)
			}
			body := template(t, doc)
			// The first text of a cell takes its empty paragraph.
			body.AddTable().AddRow().AddCell(lauda.Cm(3)).AddParagraph(none).AddText("cell")
			spaced := body.AddParagraph(lauda.ParagraphStyle{SpaceBefore: lauda.Pt(10), SpaceAfter: lauda.Pt(10)})
			spaced.AddText("changed")
			if err := spaced.SetStyle(none); err != nil {
				t.Fatal(err)
			}
			doc = reopen(t, doc)
			xml := mainXML(t, doc)
			has(t, xml, wanted...)
			has(t, part(t, doc, styles), wanted...)
			for _, old := range []string{`w:before="200"`, `w:after="200"`, `fo:margin-top="0.3528cm"`} {
				// In a .odt the style replaced by SetStyle stays, unused.
				if doc.Format() == lauda.DOCX && strings.Contains(xml, old) {
					t.Errorf("still has %s", old)
				}
			}
			if doc.Format() == lauda.DOCX && strings.Count(xml, `w:after="0"`) != 2 {
				t.Errorf("want the cell and the changed paragraph: %s", xml)
			}
		})
	}
}
