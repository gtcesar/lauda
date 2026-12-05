package lauda_test

import (
	"errors"
	"image"
	"strings"
	"testing"

	"github.com/gtcesar/lauda"
)

var wholePage = lauda.PageStyle{
	NumberFormat: lauda.FormatLowerRoman,
	Columns:      2,
	Borders:      lauda.AllBorders(lauda.Border{Width: lauda.Pt(1.5), Color: "1565C0"}),
}

func pagesXML(t *testing.T, doc lauda.Editor) string {
	t.Helper()
	if doc.Format() == lauda.DOCX {
		return mainXML(t, doc)
	}
	return part(t, doc, "styles.xml")
}

func firstSection(t *testing.T, doc lauda.Editor) lauda.Section {
	t.Helper()
	s, err := doc.Section()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestPageLayout(t *testing.T) {
	wanted := map[lauda.Format][]string{
		lauda.DOCX: {
			`<w:pgNumType w:fmt="lowerRoman"/>`, `<w:cols w:num="2" w:space="720"/>`,
			`<w:pgBorders><w:top w:val="single" w:sz="12" w:space="4" w:color="1565C0"/><w:left`,
		},
		lauda.ODT: {
			`style:num-format="i"`, `<style:columns fo:column-count="2" fo:column-gap="1.27cm"/>`,
			`fo:border-top="1.5pt solid #1565C0"`, `fo:padding-right="0.1411cm"`,
		},
	}
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			template(t, doc).AddText("x")
			firstSection(t, doc).SetPage(wholePage)
			doc = reopen(t, doc)
			has(t, pagesXML(t, doc), wanted[doc.Format()]...)

			// Only the gap, then back to one column and numbers.
			firstSection(t, doc).SetPage(lauda.PageStyle{ColumnGap: lauda.Cm(2)})
			doc = reopen(t, doc)
			gap := `w:num="2" w:space="1134"`
			if name == "odt" {
				gap = `fo:column-count="2" fo:column-gap="2cm"`
			}
			has(t, pagesXML(t, doc), gap)
			firstSection(t, doc).SetPage(lauda.PageStyle{Columns: 1, NumberFormat: lauda.FormatDecimal})
			xml := pagesXML(t, reopen(t, doc))
			if strings.Contains(xml, `w:num="2"`) || strings.Contains(xml, "style:columns") {
				t.Errorf("columns stayed: %s", xml)
			}
		})
	}
}

// A new section has the pages of the previous one, number format included, but
// does not restart the numbers.
func TestPageLayoutGoesOn(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			template(t, doc).AddText("x")
			style := wholePage
			style.FirstNumber = 3
			firstSection(t, doc).SetPage(style)
			if _, err := doc.AddSection(); err != nil {
				t.Fatal(err)
			}
			template(t, doc).AddText("y")
			xml := pagesXML(t, reopen(t, doc))
			format, start := `w:fmt="lowerRoman"`, `w:start="3"`
			if name == "odt" {
				format, start = `style:num-format="i"`, `style:page-number="3"`
				xml += mainXML(t, doc)
			}
			if strings.Count(xml, format) != 2 || strings.Count(xml, start) != 1 {
				t.Errorf("%s", xml)
			}
		})
	}
}

// What only .docx can do.
func TestPageOnlyInWord(t *testing.T) {
	for _, style := range []lauda.PageStyle{{Continuous: true}, {VAlign: lauda.VAlignMiddle}, {VAlign: lauda.VAlignBottom}} {
		docs := blankEditors(t)
		for _, doc := range docs {
			template(t, doc).AddText("x")
		}
		if _, err := docs["docx"].AddSection(style); err != nil {
			t.Fatal(err)
		}
		template(t, docs["docx"]).AddText("y")
		xml := mainXML(t, reopen(t, docs["docx"]))
		want := `<w:type w:val="continuous"/>`
		switch style.VAlign {
		case lauda.VAlignMiddle:
			want = `<w:vAlign w:val="center"/>`
		case lauda.VAlignBottom:
			want = `<w:vAlign w:val="bottom"/>`
		}
		has(t, xml, want)

		open := docs["odt"]
		before := mainXML(t, open)
		if _, err := open.AddSection(style); !errors.Is(err, lauda.ErrUnsupported) {
			t.Errorf("%+v: %v", style, err)
		}
		if mainXML(t, open) != before {
			t.Error("a refused section changed the document")
		}
		firstSection(t, open).SetPage(style)
		if err := open.Save(discard{}); !errors.Is(err, lauda.ErrUnsupported) {
			t.Errorf("%+v: %v", style, err)
		}
	}
	// The top is what a .odt does anyway.
	open := blankEditors(t)["odt"]
	template(t, open).AddText("x")
	firstSection(t, open).SetPage(lauda.PageStyle{VAlign: lauda.VAlignTop})
	reopen(t, open)
}

func TestPageLayoutRefused(t *testing.T) {
	for _, style := range []lauda.PageStyle{
		{Columns: -1}, {Columns: 46}, {ColumnGap: -1}, {NumberFormat: 9}, {VAlign: 9},
		{Borders: lauda.Borders{Top: lauda.Border{Color: "blue"}}},
	} {
		for name, doc := range blankEditors(t) {
			template(t, doc).AddText("x")
			firstSection(t, doc).SetPage(style)
			if err := doc.Save(discard{}); !errors.Is(err, lauda.ErrInvalidStyle) {
				t.Errorf("%s %+v: %v", name, style, err)
			}
		}
	}
}

// A picture added in columns fits in one of them.
func TestPictureFitsTheColumn(t *testing.T) {
	picture := pngBytes(t, image.NewRGBA(image.Rect(0, 0, 4000, 100)))
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			firstSection(t, doc).SetPage(lauda.PageStyle{
				Size: lauda.A4, Margins: &lauda.Margins{Left: lauda.Cm(2), Right: lauda.Cm(2)},
				Columns: 2, ColumnGap: lauda.Cm(1),
			})
			template(t, doc).AddImage(picture)
			want := `cx="2880042"` // the page is measured in twips
			if name == "odt" {
				want = `svg:width="8cm"`
			}
			has(t, mainXML(t, reopen(t, doc)), want)
		})
	}
}
