package lauda_test

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/docx"
	"github.com/gtcesar/lauda/odt"
)

// openWith saves a document and opens it again with options.
func openWith(doc lauda.Editor, options ...lauda.Option) (lauda.Editor, error) {
	var saved bytes.Buffer
	if err := doc.Save(&saved); err != nil {
		return nil, err
	}
	if doc.Format() == lauda.ODT {
		return odt.OpenBytes(saved.Bytes(), options...)
	}
	return docx.OpenBytes(saved.Bytes(), options...)
}

func TestDelimiters(t *testing.T) {
	for _, d := range [][2]string{{"{{", "}}"}, {"%", "%"}, {"[[", "]]"}, {"<<", ">>"}, {"«", "»"}} {
		open, close := d[0], d[1]
		mark := func(name string) string { return open + name + close }
		for name, doc := range blankEditors(t) {
			t.Run(name+" "+open, func(t *testing.T) {
				body := template(t, doc)
				body.AddText("Dear " + mark("name") + ", ${name} stays.")
				body.AddText(mark("test"))
				body.AddText("item " + mark("n"))
				body.AddText(mark("/test"))
				body.AddText(mark("block"))
				body.AddText("a " + mark("inline") + " b")
				doc, err := openWith(doc, lauda.WithDelimiters(open, close))
				if err != nil {
					t.Fatal(err)
				}
				names, err := doc.Variables()
				if err != nil || !slices.Equal(names, []string{"name", "test", "n", "/test", "block", "inline"}) {
					t.Errorf("variables %q %v", names, err)
				}
				check := func(n int, err error) {
					t.Helper()
					if err != nil || n == 0 {
						t.Fatal(n, err)
					}
				}
				check(doc.SetValue(mark("name"), "Ana"))
				check(doc.RepeatBlock("test", 2, func(i int, item lauda.Fragment) error {
					_, err := item.SetValue("n", []string{"one", "two"}[i])
					return err
				}))
				check(doc.SetBlock("block", func(c lauda.Container) { c.AddText("set") }))
				check(doc.SetInline("inline", func(p lauda.Paragraph) { p.AddText("in") }))
				text, err := doc.Text()
				if err != nil {
					t.Fatal(err)
				}
				want := "Dear Ana, ${name} stays.\nitem one\nitem two\nset\na in b"
				if !strings.Contains(text, want) {
					t.Errorf("text %q", text)
				}
			})
		}
	}
}

// The opening nearest to the closing delimiter is the one of the mark, and a
// mark without a name is only text.
func TestDelimitersAmbiguous(t *testing.T) {
	doc := blankEditors(t)["docx"]
	template(t, doc).AddText("{{ a {{b}} {{}} c}} {{d")
	doc, err := openWith(doc, lauda.WithDelimiters("{{", "}}"))
	if err != nil {
		t.Fatal(err)
	}
	if names, err := doc.Variables(); err != nil || !slices.Equal(names, []string{"b"}) {
		t.Errorf("variables %q %v", names, err)
	}
}

func TestDelimitersRefused(t *testing.T) {
	for _, d := range [][2]string{{"", "}"}, {"{", ""}, {"\n", "}"}, {"{", "\t"}} {
		for _, doc := range blankEditors(t) {
			if _, err := openWith(doc, lauda.WithDelimiters(d[0], d[1])); !errors.Is(err, lauda.ErrInvalidReference) {
				t.Errorf("%q: %v", d, err)
			}
		}
	}
}

func TestUpdateFields(t *testing.T) {
	doc, err := docx.New()
	if err != nil {
		t.Fatal(err)
	}
	for _, update := range []bool{true, true, false, true} {
		if err := doc.SetUpdateFields(update); err != nil {
			t.Fatal(err)
		}
		want := 0
		if update {
			want = 1
		}
		if got := strings.Count(part(t, doc, "word/settings.xml"), `<w:updateFields w:val="true"/>`); got != want {
			t.Errorf("%v: %d", update, got)
		}
	}
	// The request stays in its place among the other settings.
	section, err := doc.Section()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := section.Header(lauda.EvenPages); err != nil {
		t.Fatal(err)
	}
	xml := part(t, doc, "word/settings.xml")
	if even, update := strings.Index(xml, "evenAndOddHeaders"), strings.Index(xml, "updateFields"); even < 0 || even > update {
		t.Errorf("order: %s", xml)
	}
}
