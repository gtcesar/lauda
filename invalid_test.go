package lauda_test

// Input that cannot be written must be reported, never turned into a broken or
// different file in silence.

import (
	"bytes"
	"errors"
	"image"
	"image/gif"
	"io"
	"math"
	"strings"
	"testing"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/docx"
)

// refused checks that the document built by build cannot be saved.
func refused(t *testing.T, want error, build func(lauda.Editor, lauda.Container)) {
	t.Helper()
	formats(t, func(t *testing.T, doc lauda.Editor, _ func() lauda.Editor) {
		build(doc, bodyOf(t, doc))
		if err := doc.Save(io.Discard); !errors.Is(err, want) {
			t.Errorf("Save = %v, want %v", err, want)
		}
	})
}

func TestMeasuresThatCannotBeWritten(t *testing.T) {
	for name, style := range map[string]lauda.ParagraphStyle{
		"before": {SpaceBefore: -lauda.Pt(1)},
		"after":  {SpaceAfter: -lauda.Pt(1)},
	} {
		t.Run(name, func(t *testing.T) {
			refused(t, lauda.ErrInvalidStyle, func(_ lauda.Editor, b lauda.Container) { b.AddParagraph(style) })
		})
	}
	for _, size := range []float64{-1, math.Inf(1), math.NaN(), 5000} {
		refused(t, lauda.ErrInvalidStyle, func(_ lauda.Editor, b lauda.Container) {
			b.AddText("x", lauda.TextStyle{Size: size})
		})
	}
	for _, style := range []lauda.CellStyle{{ColSpan: -1}, {RowSpan: -1}} {
		refused(t, lauda.ErrInvalidStyle, func(_ lauda.Editor, b lauda.Container) {
			b.AddTable().AddRow().AddCell(lauda.Cm(2), style)
		})
	}
}

func TestTablesWithoutCells(t *testing.T) {
	refused(t, lauda.ErrInvalidStyle, func(_ lauda.Editor, b lauda.Container) { b.AddTable() })
	refused(t, lauda.ErrInvalidStyle, func(_ lauda.Editor, b lauda.Container) { b.AddTable().AddRow() })
	refused(t, lauda.ErrInvalidStyle, func(_ lauda.Editor, b lauda.Container) {
		table := b.AddTable()
		table.AddRow().AddCell(lauda.Cm(2))
		table.AddRow()
	})
	// The check is made at each save, so a table can still be filled afterwards.
	formats(t, func(t *testing.T, doc lauda.Editor, _ func() lauda.Editor) {
		table := bodyOf(t, doc).AddTable()
		if err := doc.Save(io.Discard); !errors.Is(err, lauda.ErrInvalidStyle) {
			t.Fatal(err)
		}
		table.AddRow().AddCell(lauda.Cm(2))
		if err := doc.Save(io.Discard); err != nil {
			t.Fatal(err)
		}
	})
}

func TestOverlappingCells(t *testing.T) {
	refused(t, lauda.ErrInvalidStyle, func(_ lauda.Editor, b lauda.Container) {
		table := b.AddTable()
		first := table.AddRow()
		first.AddCell(lauda.Cm(4))
		first.AddCell(lauda.Cm(4), lauda.CellStyle{RowSpan: 2})
		table.AddRow().AddCell(lauda.Cm(8), lauda.CellStyle{ColSpan: 2})
	})
}

func TestStyleMethodsReturnTheirErrors(t *testing.T) {
	formats(t, func(t *testing.T, doc lauda.Editor, _ func() lauda.Editor) {
		bodyOf(t, doc).AddText("x")
		check := func(what string, err error) {
			if !errors.Is(err, lauda.ErrInvalidStyle) {
				t.Errorf("%s = %v", what, err)
			}
		}
		bad := lauda.TextStyle{Color: "blue"}
		check("DefineStyle", doc.DefineStyle(lauda.NamedStyle{Name: "A", Text: bad}))
		check("DefineStyle spacing", doc.DefineStyle(lauda.NamedStyle{Name: "A", Paragraph: lauda.ParagraphStyle{SpaceAfter: -1}}))
		check("SetDefaultText", doc.SetDefaultText(bad))
		_, err := doc.AddSection(lauda.PageStyle{Size: lauda.PaperSize{Width: lauda.Cm(10)}})
		check("AddSection", err)
		check("itself", doc.DefineStyle(lauda.NamedStyle{Name: "Loop", BasedOn: "Loop"}))

		// A style cannot inherit from one that inherits from it.
		for _, style := range []lauda.NamedStyle{{Name: "One"}, {Name: "Two", BasedOn: "One"}} {
			if err := doc.DefineStyle(style); err != nil {
				t.Fatal(err)
			}
		}
		check("cycle", doc.DefineStyle(lauda.NamedStyle{Name: "One", BasedOn: "Two"}))

		// Nothing was left behind: the document still saves, with one section.
		if err := doc.Save(io.Discard); err != nil {
			t.Fatal(err)
		}
		if sections, err := doc.Sections(); err != nil || len(sections) != 1 {
			t.Error(len(sections), err)
		}
	})
}

func TestTableOfContentsInAHeader(t *testing.T) {
	formats(t, func(t *testing.T, doc lauda.Editor, reopen func() lauda.Editor) {
		bodyOf(t, doc).AddHeading(1, "Title")
		page, _ := doc.Section()
		if _, err := page.Header(); err != nil {
			t.Fatal(err)
		}
		doc = reopen()
		page, _ = doc.Section()
		head, err := page.Header()
		if err != nil {
			t.Fatal(err)
		}
		head.AddTOC()
		// reopen saves the first document only, and this one was opened again.
		var saved bytes.Buffer
		if err := doc.Save(&saved); err != nil {
			t.Fatal(err)
		}
		if got := bodyPart(t, doc); !strings.Contains(got, `name="_Toc`) {
			t.Errorf("the heading lost its bookmark: %s", got)
		}
	})
}

func TestTheSameMarkWithTwoValues(t *testing.T) {
	formats(t, func(t *testing.T, doc lauda.Editor, _ func() lauda.Editor) {
		bodyOf(t, doc).AddText("${x}")
		n, err := doc.SetValues(map[string]string{"x": "1", "${x}": "2"})
		if n != 0 || !errors.Is(err, lauda.ErrInvalidReference) || text(t, doc) != "${x}" {
			t.Error(n, err, text(t, doc))
		}
		if n, err := doc.SetValues(map[string]string{"x": "1", "${x}": "1"}); n != 1 || err != nil {
			t.Error(n, err)
		}
	})
}

func TestTruncatedImages(t *testing.T) {
	complete := map[string][]byte{"png": pngOf(t, 40, 30), "jpeg": jpegOf(t, 40, 30), "gif": gifOf(t, 40, 30)}
	for name, data := range complete {
		formats(t, func(t *testing.T, doc lauda.Editor, _ func() lauda.Editor) {
			bodyOf(t, doc).AddImage(data)
			// Cameras may write more after the end of the picture.
			bodyOf(t, doc).AddImage(append(append([]byte{}, data...), 0, 0, 0))
			if err := doc.Save(io.Discard); err != nil {
				t.Error(name, err)
			}
		})
		for _, size := range []int{len(data) / 2, len(data) - 3} {
			refused(t, lauda.ErrInvalidImage, func(_ lauda.Editor, b lauda.Container) { b.AddImage(data[:size]) })
		}
	}
}

func TestContentsTitleWithSpacesInOdt(t *testing.T) {
	formats(t, func(t *testing.T, doc lauda.Editor, _ func() lauda.Editor) {
		bodyOf(t, doc).AddTOC(lauda.TOCStyle{Title: " Table  of\tContents "})
		if doc.Format() != lauda.ODT {
			return
		}
		got := bodyPart(t, doc)
		if !strings.Contains(got, `>Table of Contents</text:index-title-template>`) {
			t.Error(got)
		}
	})
}

func TestEmptyContentControl(t *testing.T) {
	doc := docxWith(t, `<w:sdt><w:sdtPr><w:tag w:val="block"/><w:text/></w:sdtPr><w:sdtContent/></w:sdt>`+
		`<w:p><w:sdt><w:sdtPr><w:tag w:val="inline"/><w:text/></w:sdtPr><w:sdtContent/></w:sdt></w:p>`, `<w:p/>`)
	for _, tag := range []string{"block", "inline"} {
		if n, err := doc.SetControl(tag, "v-"+tag); n != 1 || err != nil {
			t.Fatal(tag, n, err)
		}
	}
	got := part(t, doc, "word/document.xml")
	for _, want := range []string{
		`<w:sdtContent><w:p><w:r><w:t>v-block</w:t></w:r></w:p></w:sdtContent>`,
		`<w:sdtContent><w:r><w:t>v-inline</w:t></w:r></w:sdtContent>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in %s", want, got)
		}
	}
}

func TestNewStyleIDsAvoidTableStyles(t *testing.T) {
	doc, body := blank(t)
	body.AddHeading(1, "x")
	var b strings.Builder
	if err := doc.Save(&b); err != nil {
		t.Fatal(err)
	}
	styles := strings.Replace(part(t, doc, "word/styles.xml"), "</w:styles>",
		`<w:style w:type="table" w:styleId="GridTable"><w:name w:val="Grid Table"/></w:style></w:styles>`, 1)
	again, err := docx.OpenBytes(replaceInZip(t, []byte(b.String()), "word/styles.xml", styles))
	if err != nil {
		t.Fatal(err)
	}
	if err := again.DefineStyle(lauda.NamedStyle{Name: "Grid Table"}); err != nil {
		t.Fatal(err)
	}
	if got := part(t, again, "word/styles.xml"); strings.Count(got, `w:styleId="GridTable"`) != 1 {
		t.Error(got)
	}
}

func gifOf(t *testing.T, width, height int) []byte {
	return picture(t, width, height, func(w io.Writer, img image.Image) error { return gif.Encode(w, img, nil) })
}
