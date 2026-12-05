package lauda_test

// Checks the parts of documents that use most of the library against the
// schemas of the two formats. It needs xmllint and the schemas, which are not
// part of the repository, so it is skipped unless both are there:
//
//	LAUDA_DOCX_XSD=path/to/all.xsd LAUDA_ODT_RNG=path/to/schema.rng go test ./...
//
// all.xsd is a schema that imports the transitional ones of ECMA-376.

import (
	"bytes"
	"errors"
	"image"
	"os"
	"os/exec"
	"regexp"
	"testing"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/docx"
)

// everything writes a document with a little of each thing.
func everything(t *testing.T, doc lauda.Editor) {
	t.Helper()
	picture := pngBytes(t, image.NewRGBA(image.Rect(0, 0, 4, 4)))
	body := template(t, doc)
	if err := doc.DefineStyle(lauda.NamedStyle{Name: "Quote", Paragraph: lauda.ParagraphStyle{IndentLeft: lauda.Cm(1)}}); err != nil {
		t.Fatal(err)
	}
	body.AddHeading(1, "Title")
	body.AddParagraph(lauda.ParagraphStyle{NoSpaceBefore: true, NoSpaceAfter: true}).AddText("tight")
	body.AddTOC()
	paragraph := body.AddParagraph(lauda.ParagraphStyle{
		Style: "Quote", Align: lauda.AlignJustify, LineSpacing: 1.5, IndentFirstLine: -lauda.Cm(0.5),
		Tabs:       []lauda.Tab{{Position: lauda.Cm(5), Align: lauda.TabDecimal, Leader: lauda.LeaderDots}},
		Borders:    lauda.AllBorders(lauda.Border{Color: "C00000"}),
		Background: "EEEEEE",
		KeepNext:   true, KeepLines: true, PageBreakBefore: true, WidowControl: true, ContextualSpacing: true,
	})
	for _, f := range everyTextFormat {
		paragraph.AddText(f.name, f.style)
	}
	for underline := range lauda.UnderlineWords + 1 {
		paragraph.AddText("u", lauda.TextStyle{Underline: true, UnderlineStyle: underline, Italic: true, Color: "000000", Size: 9})
	}
	paragraph.AddText("all", lauda.TextStyle{
		Bold: true, SmallCaps: true, DoubleStrike: true, Hidden: true, Color: "000000", LetterSpacing: lauda.Pt(2),
		Size: 12, UnderlineStyle: lauda.UnderlineDouble, Background: "FFFF00", Position: lauda.Superscript, Language: "en",
	})
	for wrap := lauda.WrapSquare; wrap <= lauda.WrapFront; wrap++ {
		paragraph.AddImage(picture, lauda.ImageStyle{Wrap: wrap, X: lauda.Cm(1), Y: lauda.Cm(1)})
	}
	paragraph.AddImage(picture, lauda.ImageStyle{Wrap: lauda.WrapBehind, FromPage: true, Align: lauda.AlignCenter, VAlign: lauda.VAlignBottom})
	paragraph.AddLink("#mark", "link").AddBookmark("mark").AddPageNumber().AddImage(picture)
	paragraph.AddComment("Ana").AddText("a comment")
	paragraph.AddFootnote().AddText("a note")
	list := body.AddList(lauda.ListStyle{Kind: lauda.Numbers})
	list.AddItem().AddText("item")
	levels := body.AddList(outlineList)
	for depth := range 4 {
		levels.AddItem(depth).AddText("level")
	}
	turned := body.AddTable(lauda.TableStyle{FixedLayout: true}).AddRow(lauda.RowStyle{Height: lauda.Cm(2), ExactHeight: true})
	turned.AddCell(lauda.Cm(2), lauda.CellStyle{Direction: lauda.TextBottomToTop, VAlign: lauda.VAlignMiddle}).AddText("up")
	turned.AddCell(lauda.Cm(2), lauda.CellStyle{Direction: lauda.TextTopToBottom}).AddText("down")
	table := body.AddTable(lauda.TableStyle{Borders: true, Align: lauda.AlignCenter})
	row := table.AddRow(lauda.RowStyle{Header: true, Height: lauda.Cm(1), NoSplit: true})
	row.AddCell(lauda.Cm(4), lauda.CellStyle{
		RowSpan: 2, VAlign: lauda.VAlignMiddle, Background: "ABCDEF",
		Borders: lauda.AllBorders(lauda.Border{None: true}), Margins: &lauda.Margins{Left: lauda.Cm(0.2)},
	}).AddText("tall")
	row.AddCell(lauda.Cm(4)).AddText("${row}")
	table.AddRow().AddCell(lauda.Cm(4)).AddTable().AddRow().AddCell(lauda.Cm(2)).AddText("nested")

	body.AddText("${block}")
	body.AddTable().AddRow().AddCell(lauda.Cm(4)).AddText("${value} ${value}")
	body.AddText("${/block}")
	body.AddText("${place}")
	end := body.AddText("end")
	section, err := doc.AddSection(lauda.PageStyle{
		Orientation: lauda.Landscape, Columns: 2, NumberFormat: lauda.FormatUpperRoman, FirstNumber: 2,
		Borders: lauda.AllBorders(lauda.Border{Color: "000000"}),
	})
	if err != nil {
		t.Fatal(err)
	}
	header, err := section.Header()
	if err != nil {
		t.Fatal(err)
	}
	header.AddText("header")
	last := body.AddText("last")
	// Beside the blocks where one section ends and the next one starts.
	oneCell(after(t, end), "after")
	before(t, last).AddText("before")

	if _, err := doc.RepeatBlock("block", 2, func(i int, item lauda.Fragment) error {
		_, err := item.SetInline("value", func(p lauda.Paragraph) { p.AddText("v").AddComment("Ana").AddText("c") })
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := doc.SetImage("row", picture); err != nil {
		t.Fatal(err)
	}
	if _, err := doc.SetBlock("place", func(c lauda.Container) { c.AddList().AddItem().AddText("set") }); err != nil {
		t.Fatal(err)
	}
	if word, ok := doc.(*docx.Document); ok {
		if err := word.SetUpdateFields(true); err != nil {
			t.Fatal(err)
		}
	}
	if err := doc.SetProperties(lauda.Properties{Title: "t", Keywords: "a, b"}); err != nil {
		t.Fatal(err)
	}
}

func TestAgainstSchemas(t *testing.T) {
	schemas := map[string]struct {
		file, option string
		parts        *regexp.Regexp
	}{
		"docx": {os.Getenv("LAUDA_DOCX_XSD"), "--schema",
			regexp.MustCompile(`^word/(document|styles|settings|numbering|footnotes|comments|header\d*|footer\d*)\.xml$`)},
		"odt": {os.Getenv("LAUDA_ODT_RNG"), "--relaxng", regexp.MustCompile(`^(content|styles|meta)\.xml$`)},
	}
	// Attributes that tell older programs what to skip are not in the schemas,
	// nor are the extensions of LibreOffice.
	ignorable := regexp.MustCompile(` (mc:Ignorable|loext:[a-z-]+)="[^"]*"`)
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			// Built even without the schemas: it must not fail.
			everything(t, doc)
			doc = reopen(t, doc)

			schema := schemas[name]
			if schema.file == "" {
				t.Skip("no schema given")
			}
			xmllint, err := exec.LookPath("xmllint")
			if errors.Is(err, exec.ErrNotFound) {
				t.Skip("no xmllint")
			}
			checked := 0
			for _, partName := range doc.Parts() {
				if !schema.parts.MatchString(partName) {
					continue
				}
				data, err := doc.Part(partName)
				if err != nil {
					t.Fatal(err)
				}
				command := exec.Command(xmllint, "--noout", schema.option, schema.file, "-")
				command.Stdin = bytes.NewReader(ignorable.ReplaceAll(data, nil))
				if output, err := command.CombinedOutput(); err != nil {
					t.Errorf("%s: %v\n%.2000s", partName, err, output)
				}
				checked++
			}
			if checked < 2 {
				t.Errorf("%d parts checked", checked)
			}
		})
	}
}
