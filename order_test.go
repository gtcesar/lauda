package lauda_test

// What is added stays in the order and at the place that was asked.

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/odt"
)

// shape lists the blocks of a container: the text of each paragraph, and
// "table" for a table.
func shape(c lauda.Container) []string {
	var found []string
	for _, block := range c.Blocks() {
		if p, ok := block.(lauda.Paragraph); ok {
			found = append(found, p.Text())
			continue
		}
		found = append(found, "table")
	}
	return found
}

func TestOrderAfterATable(t *testing.T) {
	for name, original := range blankEditors(t) {
		t.Run(name+" in a cell", func(t *testing.T) {
			doc := reopen(t, original)
			template(t, doc).AddTable().AddRow().AddCell(lauda.Cm(8)).AddText("anchor")
			doc = reopen(t, doc)
			cell := tableIn(t, template(t, doc)).Rows()[0].Cells()[0]
			place := after(t, paragraphOf(t, cell, "anchor"))
			oneCell(place, "nested")
			place.AddText("first")
			place.AddText("second")
			doc = reopen(t, doc)
			got := shape(tableIn(t, template(t, doc)).Rows()[0].Cells()[0])
			if want := []string{"anchor", "table", "first", "second"}; !slices.Equal(got, want) {
				t.Errorf("blocks %q, want %q", got, want)
			}
		})
		t.Run(name+" before another table", func(t *testing.T) {
			doc := reopen(t, original)
			body := template(t, doc)
			body.AddText("anchor")
			oneCell(body, "existing")
			doc = reopen(t, doc)
			place := after(t, paragraphOf(t, template(t, doc), "anchor"))
			oneCell(place, "new")
			place.AddText("first")
			place.AddText("second")
			got := shape(template(t, reopen(t, doc)))
			want := []string{"anchor", "table", "first", "second", "table"}
			if got := trimmed(got); !slices.Equal(got, want) {
				t.Errorf("blocks %q, want %q", got, want)
			}
		})
	}
}

// trimmed drops the empty paragraph a document may end with.
func trimmed(blocks []string) []string {
	if len(blocks) > 0 && blocks[len(blocks)-1] == "" {
		return blocks[:len(blocks)-1]
	}
	return blocks
}

// A paragraph written to keep two tables apart takes the next text, and goes
// when another block takes its place.
func TestNoParagraphLeftBetweenInsertedBlocks(t *testing.T) {
	for name, original := range blankEditors(t) {
		for how, ahead := range map[string]bool{"before": true, "after": false} {
			t.Run(name+" "+how, func(t *testing.T) {
				doc := reopen(t, original)
				body := template(t, doc)
				body.AddText("top")
				oneCell(body, "existing")
				doc = reopen(t, doc)
				p := paragraphOf(t, template(t, doc), "top")
				var place lauda.Container
				if ahead {
					oneCell(before(t, p), "x")
					place = before(t, p)
				} else {
					place = after(t, p)
				}
				oneCell(place, "one")
				place.AddText("text")
				got := trimmed(shape(template(t, reopen(t, doc))))
				// Only a .docx needs a paragraph to keep two tables apart.
				want := []string{"top", "table", "text", "table"}
				if ahead {
					want = []string{"table", "", "table", "text", "top", "table"}
					if name == "odt" {
						want = []string{"table", "table", "text", "top", "table"}
					}
				}
				if !slices.Equal(got, want) {
					t.Errorf("blocks %q, want %q", got, want)
				}
			})
		}
	}
}

var tabPosition = regexp.MustCompile(`style:position="([^"]+)"`)

// lastTabs is the positions of the tab stops of the last style written.
func lastTabs(xml string) []string {
	styles := regexp.MustCompile(`<style:style [^>]*style:family="paragraph".*?(</style:style>|/>)`).FindAllString(xml, -1)
	var found []string
	for _, m := range tabPosition.FindAllStringSubmatch(styles[len(styles)-1], -1) {
		found = append(found, m[1])
	}
	return found
}

func TestIndentKeepsTabStops(t *testing.T) {
	tabbed := lauda.ParagraphStyle{
		IndentLeft: lauda.Cm(1),
		Tabs:       []lauda.Tab{{Position: lauda.Cm(5), Align: lauda.TabRight}},
	}
	for what, write := range map[string]func(doc *odt.Document, body lauda.Container) lauda.Paragraph{
		"own": func(_ *odt.Document, body lauda.Container) lauda.Paragraph {
			return body.AddParagraph(tabbed).AddText("x")
		},
		"inherited": func(doc *odt.Document, body lauda.Container) lauda.Paragraph {
			if err := doc.DefineStyle(lauda.NamedStyle{Name: "Tabbed", Paragraph: tabbed}); err != nil {
				t.Fatal(err)
			}
			return body.AddParagraph(lauda.ParagraphStyle{Style: "Tabbed"}).AddText("x")
		},
	} {
		doc, err := odt.New()
		if err != nil {
			t.Fatal(err)
		}
		p := write(doc, template(t, doc))
		if err := p.SetStyle(lauda.ParagraphStyle{IndentLeft: lauda.Cm(3)}); err != nil {
			t.Fatal(err)
		}
		// 5 cm from the margin is 2 cm from an indent of 3 cm.
		if got := lastTabs(mainXML(t, doc)); !slices.Equal(got, []string{"2cm"}) {
			t.Errorf("%s: tab stops %q", what, got)
		}
		saveAndOpen(t, doc)
	}
}

func TestStyleBasedOnAHeading(t *testing.T) {
	for name, doc := range blankEditors(t) {
		t.Run(name, func(t *testing.T) {
			body := template(t, doc)
			body.AddHeading(2, "Built in")
			if err := doc.DefineStyle(lauda.NamedStyle{Name: "Sub", BasedOn: "Heading 2"}); err != nil {
				t.Fatal(err)
			}
			if err := doc.DefineStyle(lauda.NamedStyle{Name: "Deeper", BasedOn: "Sub"}); err != nil {
				t.Fatal(err)
			}
			body.AddParagraph(lauda.ParagraphStyle{Style: "Sub"}).AddText("Derived")
			body.AddParagraph(lauda.ParagraphStyle{Style: "Deeper"}).AddText("Twice")
			later := body.AddText("Later")
			if err := later.SetStyle(lauda.ParagraphStyle{Style: "Sub"}); err != nil {
				t.Fatal(err)
			}
			opened := template(t, reopen(t, doc))
			for _, text := range []string{"Derived", "Twice", "Later"} {
				if got := paragraphOf(t, opened, text).HeadingLevel(); got != 2 {
					t.Errorf("%s: level %d", text, got)
				}
			}
			if doc.Format() == lauda.ODT && strings.Count(mainXML(t, doc), "<text:h ") != 4 {
				t.Errorf("headings: %s", mainXML(t, doc))
			}
		})
	}
}
