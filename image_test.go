package lauda_test

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"strings"
	"testing"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/docx"
)

// picture draws a plain image of the given size.
func picture(t *testing.T, width, height int, encode func(io.Writer, image.Image) error) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for x := range width {
		for y := range height {
			img.Set(x, y, color.RGBA{R: 40, G: 110, B: 180, A: 255})
		}
	}
	var b bytes.Buffer
	if err := encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func pngOf(t *testing.T, width, height int) []byte {
	t.Helper()
	return picture(t, width, height, png.Encode)
}

func jpegOf(t *testing.T, width, height int) []byte {
	t.Helper()
	return picture(t, width, height, func(w io.Writer, i image.Image) error { return jpeg.Encode(w, i, nil) })
}

func TestImageSizes(t *testing.T) {
	data := pngOf(t, 200, 100)
	for name, c := range map[string]struct {
		style lauda.ImageStyle
		want  string
	}{
		"natural":      {lauda.ImageStyle{}, `cx="1905000" cy="952500"`},
		"only width":   {lauda.ImageStyle{Width: lauda.Px(100)}, `cx="952500" cy="476250"`},
		"only height":  {lauda.ImageStyle{Height: lauda.Px(50)}, `cx="952500" cy="476250"`},
		"inside a box": {lauda.ImageStyle{Width: lauda.Px(80), Height: lauda.Px(80)}, `cx="762000" cy="381000"`},
		"stretched":    {lauda.ImageStyle{Width: lauda.Px(80), Height: lauda.Px(80), Stretch: true}, `cx="762000" cy="762000"`},
	} {
		doc, body := blank(t)
		body.AddImage(data, c.style)
		if got := bodyXML(t, doc); !strings.Contains(got, "<wp:extent "+c.want+"/>") {
			t.Errorf("%s: %s", name, got)
		}
	}
}

func TestWideImageIsReducedToThePageText(t *testing.T) {
	doc, body := blank(t)
	body.AddImage(pngOf(t, 2000, 1000))
	// A4 minus two margins of 2 cm: 9638 twips.
	if got := bodyXML(t, doc); !strings.Contains(got, `<wp:extent cx="6120130" cy="3060065"/>`) {
		t.Error(got)
	}
}

func TestImagePartsAreDeclaredOnce(t *testing.T) {
	doc, body := blank(t)
	first, second := pngOf(t, 10, 10), jpegOf(t, 10, 10)
	body.AddImage(first)
	body.AddImage(first)
	body.AddParagraph().AddImage(second).AddText("caption")

	var saved bytes.Buffer
	if err := doc.Save(&saved); err != nil {
		t.Fatal(err)
	}
	again, err := docx.OpenBytes(saved.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(again.Parts(), " "); strings.Count(got, "word/media/") != 2 {
		t.Errorf("parts = %s", got)
	}
	for name, want := range map[string]string{"word/media/image1.png": "image/png", "word/media/image2.jpeg": "image/jpeg"} {
		if got, _ := again.ContentType(name); got != want {
			t.Errorf("%s = %q", name, got)
		}
	}
	rels, err := again.Relationships("word/document.xml")
	if err != nil || len(rels) != 3 { // styles and two images
		t.Errorf("relationships = %v (%v)", rels, err)
	}
	xml := part(t, again, "word/document.xml")
	for _, want := range []string{`<wp:docPr id="1"`, `<wp:docPr id="2"`, `<wp:docPr id="3"`} {
		if !strings.Contains(xml, want) {
			t.Errorf("missing %s", want)
		}
	}
}

func TestSetImageKeepsTheTextAround(t *testing.T) {
	doc := docxWith(t,
		`<w:p><w:r><w:rPr><w:b/></w:rPr><w:t xml:space="preserve">a ${ph</w:t></w:r><w:r><w:t>oto} b ${photo} c</w:t></w:r></w:p>`,
		`<w:p><w:r><w:t>${photo}</w:t></w:r></w:p>`)

	count, err := doc.SetImage("photo", pngOf(t, 10, 10))
	if err != nil || count != 3 {
		t.Fatalf("count = %d, %v", count, err)
	}
	if got := text(t, doc); strings.Contains(got, "$") || !strings.Contains(got, "a  b  c") {
		t.Errorf("text = %q", got)
	}
	body := part(t, doc, "word/document.xml")
	if got := strings.Count(body, "<w:drawing>"); got != 2 {
		t.Errorf("%d drawings: %s", got, body)
	}
	// The first mark was split: the drawing stays where it started, in bold.
	if !strings.Contains(body, `<w:r><w:rPr><w:b/></w:rPr><w:t xml:space="preserve">a </w:t><w:drawing>`) {
		t.Error(body)
	}
	// The header needs its own relationship to the same image.
	if !strings.Contains(part(t, doc, "word/header1.xml"), "<w:drawing>") {
		t.Error("header without the image")
	}
	if rels, _ := doc.Relationships("word/header1.xml"); len(rels) != 1 {
		t.Errorf("header relationships = %v", rels)
	}
}

func TestSetImageWithoutTheMarkChangesNothing(t *testing.T) {
	doc, body := blank(t)
	body.AddText("text")
	count, err := doc.SetImage("photo", pngOf(t, 10, 10))
	if err != nil || count != 0 {
		t.Fatalf("count = %d, %v", count, err)
	}
	if got := strings.Join(doc.Parts(), " "); strings.Contains(got, "media") {
		t.Error(got)
	}
}

func TestInvalidImage(t *testing.T) {
	doc, body := blank(t)
	if _, err := doc.SetImage("photo", []byte("not an image")); !errors.Is(err, lauda.ErrInvalidImage) {
		t.Errorf("SetImage = %v", err)
	}
	body.AddImage(nil)
	if err := doc.Save(io.Discard); !errors.Is(err, lauda.ErrInvalidImage) {
		t.Errorf("Save = %v", err)
	}
}

func TestGalleryInThePlaceOfAMark(t *testing.T) {
	doc, body := blank(t)
	body.AddText("${photos}")
	data := pngOf(t, 40, 30)
	_, err := doc.SetBlock("photos", func(c lauda.Container) {
		row := c.AddTable(lauda.TableStyle{Align: lauda.AlignCenter}).AddRow()
		for range 2 {
			row.AddCell(lauda.Cm(8)).AddImage(data, lauda.ImageStyle{Width: lauda.Cm(7)})
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	xml := bodyXML(t, doc)
	if strings.Count(xml, "<w:drawing>") != 2 || strings.Contains(xml, "tblBorders") || strings.Contains(xml, "<w:p/>") {
		t.Error(xml)
	}
}

func pngBytes(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
