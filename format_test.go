package lauda_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/gtcesar/lauda"
)

var everyTextFormat = []struct {
	name      string
	style     lauda.TextStyle
	docx, odt string
}{
	{"background", lauda.TextStyle{Background: "#ffff00"}, `<w:shd w:val="clear" w:color="auto" w:fill="FFFF00"/>`, `fo:background-color="#FFFF00"`},
	{"superscript", lauda.TextStyle{Position: lauda.Superscript}, `<w:vertAlign w:val="superscript"/>`, `style:text-position="super 58%"`},
	{"subscript", lauda.TextStyle{Position: lauda.Subscript}, `<w:vertAlign w:val="subscript"/>`, `style:text-position="sub 58%"`},
	{"caps", lauda.TextStyle{Caps: true}, `<w:caps/>`, `fo:text-transform="uppercase"`},
	{"small caps", lauda.TextStyle{SmallCaps: true}, `<w:smallCaps/>`, `fo:font-variant="small-caps"`},
}

func TestTextFormats(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			body := template(t, doc)
			for _, f := range everyTextFormat {
				body.AddText(f.name, f.style)
			}
			xml := mainXML(t, reopen(t, doc))
			for _, f := range everyTextFormat {
				want := f.docx
				if doc.Format() == lauda.ODT {
					want = f.odt
				}
				if !strings.Contains(xml, want) {
					t.Errorf("%s: missing %s in %s", f.name, want, xml)
				}
			}
		})
	}
}

// The same formats go in a named style and in the default of the document.
func TestTextFormatsInStyles(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			for _, f := range everyTextFormat {
				if err := doc.DefineStyle(lauda.NamedStyle{Name: f.name, Character: true, Text: f.style}); err != nil {
					t.Fatal(err)
				}
				if err := doc.SetDefaultText(f.style); err != nil {
					t.Fatal(err)
				}
			}
			template(t, doc).AddText("x", lauda.TextStyle{Style: "caps"})
			styles := "word/styles.xml"
			if doc.Format() == lauda.ODT {
				styles = "styles.xml"
			}
			doc = reopen(t, doc)
			xml := part(t, doc, styles)
			closing, named, defaults := "</w:style>", `<w:name w:val="%s"/>`, "</w:docDefaults>"
			if doc.Format() == lauda.ODT {
				closing, named, defaults = "</style:style>", `style:display-name="%s"`, "</style:default-style>"
			}
			// within is the text of the one block that holds the mark.
			within := func(mark string) string {
				for _, block := range strings.SplitAfter(xml, closing) {
					if strings.Contains(block, mark) {
						return block[strings.LastIndex(block, "<"+closing[2:len(closing)-1]+" "):]
					}
				}
				t.Fatalf("no %s in %s", mark, xml)
				return ""
			}
			before, _, _ := strings.Cut(xml, defaults)
			for _, f := range everyTextFormat {
				want := f.docx
				if doc.Format() == lauda.ODT {
					want = f.odt
				}
				mark := fmt.Sprintf(named, f.name)
				if doc.Format() == lauda.ODT && !strings.Contains(f.name, " ") {
					mark = `style:name="` + f.name + `"` // no display name is needed
				}
				if style := within(mark); !strings.Contains(style, want) {
					t.Errorf("style %s: missing %s in %s", f.name, want, style)
				}
				// The later of two that exclude each other replaced the first.
				if f.name != "superscript" && f.name != "caps" && !strings.Contains(before, want) {
					t.Errorf("defaults: missing %s in %s", want, before)
				}
			}
			// The last of the two wins, not both.
			if doc.Format() == lauda.ODT {
				start := strings.Index(xml, "<style:default-style")
				defaults := xml[start : start+strings.Index(xml[start:], "</style:default-style>")]
				if strings.Contains(defaults, "fo:text-transform") || !strings.Contains(defaults, "small-caps") {
					t.Errorf("defaults: %s", defaults)
				}
			}
			if doc.Format() == lauda.DOCX {
				defaults := xml[:strings.Index(xml, "</w:docDefaults>")]
				if strings.Contains(defaults, "<w:caps/>") || !strings.Contains(defaults, "<w:smallCaps/>") {
					t.Errorf("defaults: %s", defaults)
				}
			}
		})
	}
}

func TestTextFormatsRefused(t *testing.T) {
	for _, style := range []lauda.TextStyle{
		{Background: "yellow"}, {Position: 7}, {Caps: true, SmallCaps: true},
	} {
		for name, doc := range blankEditors(t) {
			template(t, doc).AddText("x", style)
			if err := doc.Save(discard{}); !errors.Is(err, lauda.ErrInvalidStyle) {
				t.Errorf("%s %+v: %v", name, style, err)
			}
		}
	}
}

// What the mark had gives way to what is asked, when they cannot be together.
func TestTextFormatOverInherited(t *testing.T) {
	doc := docxWith(t, `<w:p><w:r><w:rPr><w:caps/><w:highlight w:val="green"/></w:rPr><w:t>${x}</w:t></w:r></w:p>`, `<w:p/>`)
	if _, err := doc.SetInline("x", func(p lauda.Paragraph) {
		p.AddText("new", lauda.TextStyle{SmallCaps: true, Background: "FF0000"})
	}); err != nil {
		t.Fatal(err)
	}
	xml := mainXML(t, doc)
	want := `<w:rPr><w:smallCaps/><w:shd w:val="clear" w:color="auto" w:fill="FF0000"/></w:rPr>`
	if !strings.Contains(xml, want) {
		t.Errorf("missing %s in %s", want, xml)
	}
}
