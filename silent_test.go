package lauda_test

// Requests that could not be done and reported nothing, or reported it only
// when saving, after the document had already changed.

import (
	"errors"
	"strings"
	"testing"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/odt"
)

// headerMark is a document with a mark in the header, where no note goes.
func headerMark(t *testing.T, doc lauda.Editor) lauda.Editor {
	t.Helper()
	section, err := doc.Section()
	if err != nil {
		t.Fatal(err)
	}
	header, err := section.Header()
	if err != nil {
		t.Fatal(err)
	}
	header.AddText("first ${m}")
	header.AddText("${m}")
	template(t, doc).AddText("body")
	return reopen(t, doc)
}

func TestRefusedContentChangesNothing(t *testing.T) {
	fills := map[string]struct {
		add  func(p lauda.Paragraph)
		want error
	}{
		"note outside the body": {func(p lauda.Paragraph) { p.AddFootnote().AddText("no") }, lauda.ErrUnsupported},
		"invalid style": {func(p lauda.Paragraph) {
			p.AddText("x", lauda.TextStyle{Caps: true, SmallCaps: true})
		}, lauda.ErrInvalidStyle},
	}
	for name, original := range blankEditors(t) {
		for what, fill := range fills {
			for _, how := range []string{"inline", "block"} {
				t.Run(name+" "+how+" "+what, func(t *testing.T) {
					doc := headerMark(t, reopen(t, original))
					was := lines(t, doc)
					calls := 0
					// The first place is accepted, the second one is not.
					add := func(p lauda.Paragraph) {
						if calls++; calls == 2 || how == "block" {
							fill.add(p)
							return
						}
						p.AddText("fine")
					}
					var n int
					var err error
					if how == "inline" {
						n, err = doc.SetInline("m", add)
					} else {
						n, err = doc.SetBlock("m", func(c lauda.Container) { add(c.AddText("t")) })
					}
					if n != 0 || !errors.Is(err, fill.want) {
						t.Errorf("= %d, %v", n, err)
					}
					if err := doc.Err(); err != nil {
						t.Errorf("Err = %v", err)
					}
					if got := lines(t, doc); got != was {
						t.Errorf("text %q, was %q", got, was)
					}
					saveAndOpen(t, doc)
				})
			}
		}
	}
}

func TestBlockGivenUpLeavesNothing(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			body := template(t, doc)
			body.AddText("${m}")
			body.AddParagraph(lauda.ParagraphStyle{PageBreakBefore: true}).AddText("${m}")
			was := mainXML(t, doc)
			calls := 0
			_, err := doc.SetBlock("m", func(c lauda.Container) {
				c.AddText("made").AddComment("Ana").AddText("left over")
				c.AddTable() // without rows
				if calls++; calls == 2 {
					c.AddHeading(99, "no")
				}
			})
			if !errors.Is(err, lauda.ErrInvalidStyle) {
				t.Fatalf("SetBlock = %v", err)
			}
			if got := mainXML(t, doc); strings.Contains(got, "made") || strings.Count(got, "${m}") != 2 {
				t.Errorf("content changed:\n%s\nwas:\n%s", got, was)
			}
			saveAndOpen(t, doc)
			if comments, err := doc.Comments(); err != nil || len(comments) != 0 {
				t.Errorf("comments %v %v", comments, err)
			}
		})
	}
}

func TestHeaderRowAfterTheBody(t *testing.T) {
	for name, original := range blankEditors(t) {
		for _, kind := range []string{"new", "existing"} {
			t.Run(name+" "+kind, func(t *testing.T) {
				doc := reopen(t, original)
				table := template(t, doc).AddTable()
				table.AddRow().AddCell(lauda.Cm(4)).AddText("data")
				if kind == "existing" {
					doc = reopen(t, doc)
					table = tableIn(t, template(t, doc))
				}
				row := table.AddRow(lauda.RowStyle{Header: true})
				if kind == "new" {
					row.AddCell(lauda.Cm(4)).AddText("late")
				}
				if err := doc.Err(); !errors.Is(err, lauda.ErrUnsupported) {
					t.Errorf("Err = %v", err)
				}
			})
		}
	}
}

func TestSizesAndChoicesOfATable(t *testing.T) {
	one := func(c lauda.Container) lauda.Row { return c.AddTable().AddRow() }
	for what, build := range map[string]func(c lauda.Container){
		"table width": func(c lauda.Container) {
			c.AddTable(lauda.TableStyle{Width: -lauda.Cm(5)}).AddRow().AddCell(lauda.Cm(1))
		},
		"table alignment": func(c lauda.Container) {
			c.AddTable(lauda.TableStyle{Align: 99}).AddRow().AddCell(lauda.Cm(1))
		},
		"row height": func(c lauda.Container) {
			c.AddTable().AddRow(lauda.RowStyle{Height: -lauda.Cm(2)}).AddCell(lauda.Cm(1))
		},
		"cell width": func(c lauda.Container) { one(c).AddCell(-lauda.Cm(3)) },
		"vertical alignment": func(c lauda.Container) {
			one(c).AddCell(lauda.Cm(1), lauda.CellStyle{VAlign: 99})
		},
	} {
		for name, doc := range blankEditors(t) {
			build(template(t, doc))
			if err := doc.Err(); !errors.Is(err, lauda.ErrInvalidStyle) {
				t.Errorf("%s %s: Err = %v", name, what, err)
			}
		}
	}
	for name, doc := range blankEditors(t) {
		template(t, doc).AddTable().AddRow().AddCell(lauda.Cm(1))
		opened := reopen(t, doc)
		tableIn(t, template(t, opened)).AddRow(lauda.RowStyle{Height: -lauda.Cm(2)})
		if err := opened.Err(); !errors.Is(err, lauda.ErrInvalidStyle) {
			t.Errorf("%s new row: Err = %v", name, err)
		}
	}
}

func TestTooManySpacesInOneParagraph(t *testing.T) {
	doc := odtWith(t, `<text:p>a<text:s text:c="700000"/><text:s text:c="700000"/>b</text:p>`)
	p := template(t, doc).Blocks()[0].(lauda.Paragraph)
	if got := p.Text(); got != "" {
		t.Errorf("%d bytes of text", len(got))
	}
	if n, err := p.Replace("a", "c"); n != 0 || !errors.Is(err, lauda.ErrTooLarge) {
		t.Errorf("Replace = %d, %v", n, err)
	}
}

func TestKeywordsWithoutWords(t *testing.T) {
	for name, doc := range blankEditors(t) {
		if err := doc.SetProperties(lauda.Properties{Keywords: "red, blue"}); err != nil {
			t.Fatal(err)
		}
		if err := doc.SetProperties(lauda.Properties{Subject: "s", Keywords: " , "}); err != nil {
			t.Fatal(err)
		}
		got, err := reopen(t, doc).Properties()
		if err != nil || !strings.Contains(got.Keywords, "red") || !strings.Contains(got.Keywords, "blue") {
			t.Errorf("%s: keywords %q %v", name, got.Keywords, err)
		}
	}
}

func TestNoPropertiesCreateNothing(t *testing.T) {
	for name, doc := range blankEditors(t) {
		before := len(doc.Parts())
		for _, properties := range []lauda.Properties{{}, {Keywords: ","}} {
			if err := doc.SetProperties(properties); err != nil {
				t.Fatal(err)
			}
		}
		if after := len(reopen(t, doc).Parts()); after != before {
			t.Errorf("%s: %d parts, were %d", name, after, before)
		}
	}
}

func TestRemoveAPaintedParagraphThatBreaksThePage(t *testing.T) {
	doc, err := odt.New()
	if err != nil {
		t.Fatal(err)
	}
	body := template(t, doc)
	body.AddText("before")
	body.AddParagraph(lauda.ParagraphStyle{PageBreakBefore: true, Background: "FF0000"}).AddText("gone")
	if err := paragraphOf(t, body, "gone").Remove(); err != nil {
		t.Fatal(err)
	}
	xml := mainXML(t, doc)
	name := xml[strings.Index(xml, ">before</text:p>"):]
	name = name[strings.Index(name, `text:style-name="`)+len(`text:style-name="`):]
	name = name[:strings.Index(name, `"`)]
	style := xml[strings.Index(xml, `style:name="`+name+`"`):]
	style = style[:strings.Index(style, "</style:style>")]
	if !strings.Contains(style, `fo:break-before="page"`) || strings.Contains(style, "background") {
		t.Errorf("style %s: %s", name, style)
	}
}
