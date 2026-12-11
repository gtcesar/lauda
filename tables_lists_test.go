package lauda_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/docx"
)

func TestTableLayoutAndDirection(t *testing.T) {
	wanted := map[lauda.Format][]string{
		lauda.DOCX: {
			`<w:tblLayout w:type="fixed"/>`, `<w:trHeight w:val="567" w:hRule="exact"/>`,
			`<w:textDirection w:val="btLr"/>`, `<w:textDirection w:val="tbRl"/>`,
		},
		lauda.ODT: {
			`style:row-height="1cm" style:use-optimal-row-height="false"`,
			`style:writing-mode="sideways-lr" loext:writing-mode="bt-lr"`, `style:writing-mode="tb-rl"`,
			`xmlns:loext="urn:org:documentfoundation:names:experimental:office:xmlns:loext:1.0"`,
		},
	}
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			table := template(t, doc).AddTable(lauda.TableStyle{FixedLayout: true, Borders: true})
			row := table.AddRow(lauda.RowStyle{Height: lauda.Cm(1), ExactHeight: true})
			row.AddCell(lauda.Cm(2), lauda.CellStyle{Direction: lauda.TextBottomToTop}).AddText("up")
			row.AddCell(lauda.Cm(2), lauda.CellStyle{Direction: lauda.TextTopToBottom}).AddText("down")
			doc = reopen(t, doc)
			has(t, mainXML(t, doc), wanted[doc.Format()]...)
			// A row appended later may change the rule.
			tableIn(t, template(t, doc)).AddRow(lauda.RowStyle{Height: lauda.Cm(2)})
			xml := mainXML(t, reopen(t, doc))
			want := `<w:trHeight w:val="1134" w:hRule="atLeast"/>`
			if name == "odt" {
				want = `style:min-row-height="2cm"`
			}
			has(t, xml, want)
		})
	}
}

func TestTableStyleByName(t *testing.T) {
	const styles = `<w:style w:type="table" w:styleId="LightShading"><w:name w:val="Light Shading"/></w:style>`
	for _, name := range []string{"LightShading", "light shading"} {
		doc := docxWithStyles(t, styles)
		template(t, doc).AddTable(lauda.TableStyle{Style: name}).AddRow().AddCell(lauda.Cm(3)).AddText("x")
		xml := mainXML(t, reopen(t, doc))
		has(t, xml, `<w:tblPr><w:tblStyle w:val="LightShading"/>`, `<w:tblLook w:val="04A0"`)
		if strings.Contains(xml, "tblCellMar") {
			t.Errorf("margins over the style: %s", xml)
		}
	}
	docs := blankEditors(t)
	for name, want := range map[string]error{"docx": lauda.ErrUnknownStyle, "odt": lauda.ErrUnsupported} {
		doc := docs[name]
		template(t, doc).AddTable(lauda.TableStyle{Style: "Nope"}).AddRow().AddCell(lauda.Cm(3))
		if err := doc.Save(discard{}); !errors.Is(err, want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

var outlineList = lauda.ListStyle{Kind: lauda.Numbers, Levels: []lauda.ListLevel{
	{Pattern: "Art. %", Format: lauda.FormatUpperRoman, Start: 3, Indent: lauda.Cm(2), Hanging: lauda.Cm(1.5)},
	{Format: lauda.FormatDecimal, Parents: true, Pattern: "(%)", Indent: lauda.Cm(3)},
	{Bullet: "–"},
}}

func TestListLevels(t *testing.T) {
	wanted := map[lauda.Format][]string{
		lauda.DOCX: {
			`<w:start w:val="3"/><w:numFmt w:val="upperRoman"/><w:lvlText w:val="Art. %1"/>`,
			// The room asked for the number, and the usual one.
			`<w:ind w:left="1134" w:hanging="850"/>`,
			`<w:numFmt w:val="decimal"/><w:lvlText w:val="(%1.%2)"/>`, `<w:ind w:left="1701" w:hanging="360"/>`,
			`<w:numFmt w:val="bullet"/><w:lvlText w:val="–"/>`,
			// The fourth level follows the kind of the list.
			`<w:numFmt w:val="decimal"/><w:lvlText w:val="%4."/>`,
		},
		lauda.ODT: {
			`style:num-format="I" style:num-prefix="Art. " text:start-value="3"`,
			`style:num-format="1" style:num-prefix="(" style:num-suffix=")" text:display-levels="2"`,
			`fo:text-indent="-1.5cm" fo:margin-left="2cm"`,
			`fo:text-indent="-0.635cm" fo:margin-left="3cm"`, `text:bullet-char="–"`,
		},
	}
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			list := template(t, doc).AddList(outlineList)
			for depth := range 4 {
				list.AddItem(depth).AddText("item")
			}
			doc = reopen(t, doc)
			xml := mainXML(t, doc)
			if name == "docx" {
				xml = part(t, doc, "word/numbering.xml")
			}
			has(t, xml, wanted[doc.Format()]...)
		})
	}
}

func TestTablesAndListsRefused(t *testing.T) {
	level := func(l lauda.ListLevel) func(lauda.Container) {
		return func(c lauda.Container) {
			c.AddList(lauda.ListStyle{Levels: []lauda.ListLevel{l}}).AddItem().AddText("x")
		}
	}
	cell := func(row lauda.RowStyle, style lauda.CellStyle) func(lauda.Container) {
		return func(c lauda.Container) { c.AddTable().AddRow(row).AddCell(lauda.Cm(2), style) }
	}
	for what, add := range map[string]func(lauda.Container){
		"two characters": level(lauda.ListLevel{Bullet: "ab"}),
		"both":           level(lauda.ListLevel{Bullet: "-", Start: 2}),
		"no place":       level(lauda.ListLevel{Pattern: "x"}),
		"two places":     level(lauda.ListLevel{Pattern: "%%"}),
		"format":         level(lauda.ListLevel{Format: 9}),
		"indent":         level(lauda.ListLevel{Indent: -1}),
		"hanging":        level(lauda.ListLevel{Hanging: -1}),
		"out of margin":  level(lauda.ListLevel{Indent: lauda.Cm(1), Hanging: lauda.Cm(1.5)}),
		"out of usual":   level(lauda.ListLevel{Hanging: lauda.Cm(1.5)}),
		"ten levels": func(c lauda.Container) {
			c.AddList(lauda.ListStyle{Levels: make([]lauda.ListLevel, 10)}).AddItem().AddText("x")
		},
		"exact of nothing": cell(lauda.RowStyle{ExactHeight: true}, lauda.CellStyle{}),
		"direction":        cell(lauda.RowStyle{}, lauda.CellStyle{Direction: 7}),
	} {
		for name, doc := range blankEditors(t) {
			add(template(t, doc))
			if err := doc.Save(discard{}); !errors.Is(err, lauda.ErrInvalidStyle) {
				t.Errorf("%s, %s: %v", name, what, err)
			}
		}
	}
}

// docxWithStyles is a document that has these styles.
func docxWithStyles(t *testing.T, styles string) lauda.Editor {
	t.Helper()
	doc, err := docx.OpenBytes(zipOf(t, map[string]string{
		"[Content_Types].xml":          `<Types><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`,
		"_rels/.rels":                  `<Relationships><Relationship Id="r1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`,
		"word/_rels/document.xml.rels": `<Relationships><Relationship Id="s1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/></Relationships>`,
		"word/document.xml":            `<w:document ` + wordNS + `><w:body/></w:document>`,
		"word/styles.xml":              `<w:styles ` + wordNS + `>` + styles + `</w:styles>`,
	}))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}
