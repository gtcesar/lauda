package lauda_test

import (
	"errors"
	"image"
	"strings"
	"testing"

	"github.com/gtcesar/lauda"
)

func TestFloatingImages(t *testing.T) {
	picture := pngBytes(t, image.NewRGBA(image.Rect(0, 0, 96, 96)))
	cases := []struct {
		style     lauda.ImageStyle
		docx, odt []string
	}{
		{
			lauda.ImageStyle{Wrap: lauda.WrapSquare, X: lauda.Cm(1), Y: lauda.Cm(-0.5)},
			[]string{`behindDoc="0"`, `distL="114300"`, `<wp:positionH relativeFrom="column"><wp:posOffset>360000</wp:posOffset>`,
				`<wp:positionV relativeFrom="paragraph"><wp:posOffset>-180000</wp:posOffset>`, `<wp:wrapSquare wrapText="bothSides"/>`},
			[]string{`style:wrap="parallel"`, `svg:x="1cm"`, `svg:y="-0.5cm"`, `style:horizontal-rel="paragraph"`},
		},
		{
			lauda.ImageStyle{Wrap: lauda.WrapTopBottom, Align: lauda.AlignRight},
			[]string{`<wp:align>right</wp:align>`, `<wp:wrapTopAndBottom/>`},
			[]string{`style:horizontal-pos="right"`, `style:wrap="none"`},
		},
		{
			lauda.ImageStyle{Wrap: lauda.WrapBehind, FromPage: true, Align: lauda.AlignCenter, VAlign: lauda.VAlignMiddle},
			[]string{`behindDoc="1"`, `<wp:positionH relativeFrom="page"><wp:align>center</wp:align>`,
				`<wp:positionV relativeFrom="page"><wp:align>center</wp:align>`, `<wp:wrapNone/>`},
			[]string{`style:run-through="background"`, `style:horizontal-rel="page"`, `style:horizontal-pos="center"`, `style:vertical-pos="middle"`},
		},
		{
			lauda.ImageStyle{Wrap: lauda.WrapFront},
			[]string{`behindDoc="0"`, `<wp:wrapNone/>`},
			[]string{`style:run-through="foreground"`, `text:anchor-type="paragraph"`},
		},
	}
	for i, c := range cases {
		for name, doc := range blankEditors(t) {
			template(t, doc).AddText("text ").AddImage(picture, c.style)
			doc = reopen(t, doc)
			want := c.docx
			if name == "odt" {
				want = c.odt
			}
			xml := mainXML(t, doc)
			has(t, xml, want...)
			if strings.Contains(xml, "wp:inline") || strings.Contains(xml, `anchor-type="as-char"`) {
				t.Errorf("case %d, %s: in the line: %s", i, name, xml)
			}
		}
	}
}

// A watermark is an image behind the text of the header; marks take one too.
func TestFloatingImageInHeaderAndMark(t *testing.T) {
	picture := pngBytes(t, image.NewRGBA(image.Rect(0, 0, 96, 96)))
	behind := lauda.ImageStyle{Wrap: lauda.WrapBehind, FromPage: true, Align: lauda.AlignCenter, VAlign: lauda.VAlignMiddle}
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			header, err := firstSection(t, doc).Header()
			if err != nil {
				t.Fatal(err)
			}
			header.AddImage(picture, behind)
			template(t, doc).AddText("a ${stamp} b")
			if n, err := doc.SetImage("stamp", picture, lauda.ImageStyle{Wrap: lauda.WrapFront, X: lauda.Cm(2)}); n != 1 || err != nil {
				t.Fatal(n, err)
			}
			doc = reopen(t, doc)
			if text, err := doc.Text(); err != nil || !strings.Contains(text, "a  b") {
				t.Errorf("%q %v", text, err)
			}
			if name == "docx" {
				has(t, part(t, doc, "word/header1.xml"), `behindDoc="1"`)
				has(t, mainXML(t, doc), `<wp:wrapNone/>`)
			} else {
				has(t, part(t, doc, "styles.xml"), `style:run-through="background"`)
				has(t, mainXML(t, doc), `svg:x="2cm"`)
			}
		})
	}
}

func TestFloatingImagesRefused(t *testing.T) {
	picture := pngBytes(t, image.NewRGBA(image.Rect(0, 0, 4, 4)))
	for _, style := range []lauda.ImageStyle{
		{Wrap: 9}, {X: 1}, {Y: 1}, {FromPage: true}, {Align: lauda.AlignCenter}, {VAlign: lauda.VAlignTop},
		{Wrap: lauda.WrapSquare, Align: lauda.AlignJustify},
		{Wrap: lauda.WrapSquare, Align: lauda.AlignLeft, X: 1},
		{Wrap: lauda.WrapSquare, VAlign: lauda.VAlignTop},
		{Wrap: lauda.WrapSquare, FromPage: true, VAlign: lauda.VAlignTop, Y: 1},
	} {
		for name, doc := range blankEditors(t) {
			template(t, doc).AddImage(picture, style)
			if err := doc.Save(discard{}); !errors.Is(err, lauda.ErrInvalidStyle) {
				t.Errorf("%s %+v: %v", name, style, err)
			}
		}
	}
}
