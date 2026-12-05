package lauda_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"image"
	"io"
	"strings"
	"testing"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/docx"
	"github.com/gtcesar/lauda/odt"
)

// rewritten saves a document, changes one of its parts and opens the result.
func rewritten(t *testing.T, doc lauda.Editor, name string, change func(string) string) lauda.Editor {
	t.Helper()
	var saved, out bytes.Buffer
	if err := doc.Save(&saved); err != nil {
		t.Fatal(err)
	}
	r, err := zip.NewReader(bytes.NewReader(saved.Bytes()), int64(saved.Len()))
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(&out)
	for _, f := range r.File {
		in, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		content, err := io.ReadAll(in)
		if err != nil {
			t.Fatal(err)
		}
		if f.Name == name {
			changed := change(string(content))
			if changed == string(content) {
				t.Fatalf("nothing changed in %s", content)
			}
			content = []byte(changed)
		}
		target, err := w.CreateHeader(&zip.FileHeader{Name: f.Name, Method: f.Method})
		if err != nil {
			t.Fatal(err)
		}
		target.Write(content)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	var opened lauda.Editor
	if doc.Format() == lauda.DOCX {
		opened, err = docx.OpenBytes(out.Bytes())
	} else {
		opened, err = odt.OpenBytes(out.Bytes())
	}
	if err != nil {
		t.Fatal(err)
	}
	return opened
}

// aliased gives the namespace of a prefix a second one, declared on the root,
// and writes the name with it.
func aliased(prefix string, names ...string) func(string) string {
	return func(xml string) string {
		at := strings.Index(xml, "xmlns:"+prefix+`="`)
		if at < 0 {
			return xml
		}
		address := xml[at+len("xmlns:"+prefix+`="`):]
		address = address[:strings.Index(address, `"`)]
		changed := xml
		for _, name := range names {
			changed = strings.ReplaceAll(changed, name, strings.Replace(name, prefix+":", "other"+prefix+":", 1))
		}
		if changed == xml {
			return xml
		}
		return changed[:at] + `xmlns:other` + prefix + `="` + address + `" ` + changed[at:]
	}
}

func once(t *testing.T, xml string, wanted ...string) {
	t.Helper()
	for _, want := range wanted {
		if n := strings.Count(xml, want); n != 1 {
			t.Errorf("%s written %d times in %s", want, n, xml)
		}
	}
}

// What is already there under another prefix is changed, not written beside.
func TestOtherPrefixesOfPagesAndRows(t *testing.T) {
	page := lauda.PageStyle{Columns: 2, ColumnGap: lauda.Cm(1), Borders: lauda.Borders{Top: lauda.Border{Color: "FF0000"}}}
	change := lauda.PageStyle{Columns: 3, Borders: lauda.Borders{Top: lauda.Border{Color: "0000FF"}}}
	for name, doc := range blankEditors(t) {
		first, err := doc.Section()
		if err != nil {
			t.Fatal(err)
		}
		first.SetPage(page)
		part1, alias := "word/document.xml", aliased("w", `w:num=`)
		if name == "odt" {
			part1 = "styles.xml"
			alias = func(xml string) string {
				return aliased("fo", `fo:border-top=`)(aliased("style", `<style:columns `, `</style:columns>`)(xml))
			}
		}
		doc = rewritten(t, doc, part1, alias)
		second, err := doc.Section()
		if err != nil {
			t.Fatal(err)
		}
		second.SetPage(change)
		xml := part(t, doc, part1)
		if name == "docx" {
			once(t, xml, `:num="`)
			has(t, xml, `w:num="3"`)
		} else {
			once(t, xml, `:columns `, `:border-top=`)
			has(t, xml, `fo:column-count="3"`, "#0000FF")
		}
		if err := doc.Err(); err != nil {
			t.Error(err)
		}
	}

	doc := blankEditors(t)["odt"]
	template(t, doc).AddTable().AddRow(lauda.RowStyle{Height: lauda.Cm(1), ExactHeight: true}).AddCell(lauda.Cm(3)).AddText("a")
	doc = rewritten(t, doc, "content.xml", aliased("table", `table:style-name="LRow1"`))
	table := template(t, doc).Blocks()[0].(lauda.Table)
	table.AddRow(lauda.RowStyle{Height: lauda.Cm(2), ExactHeight: true}).Cells()[0].AddText("b")
	xml := mainXML(t, doc)
	for _, row := range strings.Split(xml, "<table:table-row ")[1:] {
		once(t, row[:strings.Index(row, ">")], ":style-name=")
	}
	has(t, xml, `style:row-height="2cm"`)
}

// A part that cannot be changed is found before another one is.
func TestImageAllOrNothing(t *testing.T) {
	picture := pngBytes(t, image.NewRGBA(image.Rect(0, 0, 4, 4)))
	doc := blankEditors(t)["odt"]
	template(t, doc).AddText("${photo}")
	section, err := doc.Section()
	if err != nil {
		t.Fatal(err)
	}
	header, err := section.Header()
	if err != nil {
		t.Fatal(err)
	}
	header.AddText("${photo}")
	doc = rewritten(t, doc, "styles.xml", func(xml string) string {
		return strings.Replace(xml, "urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0", "urn:other", 1)
	})
	n, err := doc.SetImage("photo", picture)
	if n != 0 || !errors.Is(err, lauda.ErrUnsupported) {
		t.Fatal(n, err)
	}
	if got := text(t, doc); strings.Count(got, "${photo}") != 2 {
		t.Errorf("%q", got)
	}
}

func TestImageFarAway(t *testing.T) {
	picture := pngBytes(t, image.NewRGBA(image.Rect(0, 0, 4, 4)))
	for _, style := range []lauda.ImageStyle{{X: lauda.Cm(6000)}, {Y: -lauda.Cm(6000)}} {
		style.Wrap = lauda.WrapFront
		for name, doc := range blankEditors(t) {
			template(t, doc).AddImage(picture, style)
			if err := doc.Save(discard{}); !errors.Is(err, lauda.ErrInvalidStyle) {
				t.Error(name, err)
			}
		}
	}
}

// A picture without a size fits the column of the section it goes to.
func TestPictureFitsItsOwnSection(t *testing.T) {
	wide := pngBytes(t, image.NewRGBA(image.Rect(0, 0, 2000, 10)))
	for name, doc := range blankEditors(t) {
		section, err := doc.Section()
		if err != nil {
			t.Fatal(err)
		}
		section.SetPage(lauda.PageStyle{Columns: 2, ColumnGap: lauda.Cm(1)})
		body := template(t, doc)
		body.AddText("first")
		body.AddText("${image}")
		if _, err := doc.AddSection(lauda.PageStyle{Columns: 1}); err != nil {
			t.Fatal(err)
		}
		doc = reopen(t, doc)
		template(t, doc).Blocks()[0].(lauda.Paragraph).AddImage(wide)
		if n, err := doc.SetImage("image", wide); n != 1 || err != nil {
			t.Fatal(n, err)
		}
		narrow := `cx="2880042"`
		if name == "odt" {
			narrow = `svg:width="8cm"`
		}
		xml := mainXML(t, doc)
		// docx says the width of a picture twice.
		if got := strings.Count(xml, narrow); got < 2 {
			t.Errorf("%s: %d narrow pictures in %s", name, got, xml)
		}
	}
}

// The columns under a merged title take the widths of their own cells.
func TestColumnsUnderAMergedCell(t *testing.T) {
	for name, doc := range blankEditors(t) {
		table := template(t, doc).AddTable(lauda.TableStyle{FixedLayout: true})
		table.AddRow().AddCell(lauda.Cm(10), lauda.CellStyle{ColSpan: 2}).AddText("title")
		row := table.AddRow()
		row.AddCell(lauda.Cm(3)).AddText("a")
		row.AddCell(lauda.Cm(7)).AddText("b")
		doc = reopen(t, doc)
		if name == "docx" {
			has(t, mainXML(t, doc), `<w:gridCol w:w="1701"/><w:gridCol w:w="3969"/>`)
		} else {
			has(t, mainXML(t, doc), `style:column-width="3cm"`, `style:column-width="7cm"`, `style:width="10cm"`)
		}
	}
}

func TestStylesThatWereIgnored(t *testing.T) {
	refused := map[string]func(lauda.Editor){
		"justified table": func(d lauda.Editor) {
			template(t, d).AddTable(lauda.TableStyle{Align: lauda.AlignJustify}).AddRow().AddCell(lauda.Cm(2))
		},
		"alignment":   func(d lauda.Editor) { template(t, d).AddParagraph(lauda.ParagraphStyle{Align: 99}) },
		"orientation": func(d lauda.Editor) { s, _ := d.Section(); s.SetPage(lauda.PageStyle{Orientation: 99}) },
		"first number of symbols": func(d lauda.Editor) {
			template(t, d).AddList(lauda.ListStyle{Start: 5}).AddItem()
		},
		"list without items": func(d lauda.Editor) { template(t, d).AddList(lauda.ListStyle{Start: -1}) },
	}
	for what, build := range refused {
		for name, doc := range blankEditors(t) {
			build(doc)
			if err := doc.Save(discard{}); !errors.Is(err, lauda.ErrInvalidStyle) {
				t.Error(what, name, err)
			}
		}
	}

	doc := blankEditors(t)["odt"]
	section, err := doc.Section()
	if err != nil {
		t.Fatal(err)
	}
	section.SetPage(lauda.PageStyle{ColumnGap: lauda.Cm(2)})
	section.SetPage(lauda.PageStyle{Columns: 2})
	has(t, part(t, doc, "styles.xml"), `fo:column-count="2" fo:column-gap="2cm"`)
}

func TestListSymbolsStayInTheMargin(t *testing.T) {
	style := lauda.ListStyle{Kind: lauda.Numbers, Levels: []lauda.ListLevel{
		{Bullet: "•", Indent: lauda.Cm(0.2)}, {Parents: true, Pattern: "(%)"},
	}}
	for name, doc := range blankEditors(t) {
		list := template(t, doc).AddList(style)
		list.AddItem().AddText("a")
		list.AddItem(1).AddText("b")
		if name == "docx" {
			// The symbol above gives no number to put before this one.
			has(t, part(t, doc, "word/numbering.xml"), `w:left="113" w:hanging="113"`, `<w:lvlText w:val="(%2)"/>`)
		} else {
			xml := mainXML(t, doc)
			has(t, xml, `fo:text-indent="-0.2cm" fo:margin-left="0.2cm"`)
			if strings.Contains(xml, `text:display-levels="2"`) {
				t.Error(xml)
			}
		}
	}
}

// UnderlineSingle underlines by itself, and replaces another line in a mark.
func TestSingleUnderline(t *testing.T) {
	for name, doc := range blankEditors(t) {
		template(t, doc).AddText("x", lauda.TextStyle{UnderlineStyle: lauda.UnderlineSingle})
		want := `<w:u w:val="single"/>`
		if name == "odt" {
			want = `style:text-underline-style="solid"`
		}
		has(t, mainXML(t, doc), want)
	}
	doc := blankEditors(t)["odt"]
	template(t, doc).AddText("a ${x} b", lauda.TextStyle{UnderlineStyle: lauda.UnderlineDouble, DoubleStrike: true})
	doc = reopen(t, doc)
	if _, err := doc.SetInline("x", func(p lauda.Paragraph) {
		p.AddText("s", lauda.TextStyle{Underline: true, Strike: true})
	}); err != nil {
		t.Fatal(err)
	}
	has(t, mainXML(t, doc), `style:text-underline-type="single"`, `style:text-line-through-type="single"`)
}

func TestLanguagesOfOtherScriptsStay(t *testing.T) {
	doc := blankEditors(t)["docx"]
	template(t, doc).AddText("${x}", lauda.TextStyle{Language: "en-US"})
	doc = rewritten(t, doc, "word/document.xml", func(xml string) string {
		return strings.Replace(xml, `<w:lang w:val="en-US"/>`, `<w:lang w:val="en-US" w:eastAsia="ja-JP" w:bidi="ar-SA"/>`, 1)
	})
	if _, err := doc.SetInline("x", func(p lauda.Paragraph) { p.AddText("s", lauda.TextStyle{Language: "pt-BR"}) }); err != nil {
		t.Fatal(err)
	}
	has(t, mainXML(t, doc), `<w:lang w:val="pt-BR" w:eastAsia="ja-JP" w:bidi="ar-SA"/>`)
}

func TestMarkNameWithoutItsEnd(t *testing.T) {
	for name, doc := range blankEditors(t) {
		template(t, doc).AddText("{{foo}}")
		opened, err := openWith(doc, lauda.WithDelimiters("{{", "}}"))
		if err != nil {
			t.Fatal(err)
		}
		if n, err := opened.SetValue("{{foo", "X"); n != 0 || err != nil {
			t.Error(name, n, err)
		}
	}
}
