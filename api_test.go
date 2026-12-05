package lauda_test

import (
	"errors"
	"io"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/docx"
	"github.com/gtcesar/lauda/odt"
)

// TestDocumentSurface keeps internal helpers out of the public API. A new
// public method has to be added here on purpose.
func TestDocumentSurface(t *testing.T) {
	editor := methods(reflect.TypeFor[lauda.Editor]())
	for _, c := range []struct {
		document reflect.Type
		extra    []string // what only this format has
	}{
		{reflect.TypeFor[*docx.Document](), []string{"ContentType", "Controls", "MainPart", "Relationships", "SetControl", "SetUpdateFields"}},
		{reflect.TypeFor[*odt.Document](), []string{"Manifest", "MediaType"}},
	} {
		want := slices.Sorted(slices.Values(append(slices.Clone(editor), c.extra...)))
		if got := methods(c.document); !slices.Equal(got, want) {
			t.Errorf("%v has methods\n%s\nwant\n%s", c.document, strings.Join(got, " "), strings.Join(want, " "))
		}
		for _, field := range reflect.VisibleFields(c.document.Elem()) {
			if field.IsExported() {
				t.Errorf("%v exposes the field %s", c.document, field.Name)
			}
		}
	}
}

// methods returns the names of the exported methods, in order.
func methods(t reflect.Type) []string {
	var names []string
	for i := range t.NumMethod() {
		names = append(names, t.Method(i).Name)
	}
	return names
}

// Only lauda implements its interfaces, so that they can gain methods.
func TestInterfacesAreSealed(t *testing.T) {
	for _, i := range []reflect.Type{
		reflect.TypeFor[lauda.Document](), reflect.TypeFor[lauda.Editor](), reflect.TypeFor[lauda.Container](),
		reflect.TypeFor[lauda.Paragraph](), reflect.TypeFor[lauda.Table](), reflect.TypeFor[lauda.Row](),
		reflect.TypeFor[lauda.Cell](), reflect.TypeFor[lauda.Block](), reflect.TypeFor[lauda.Section](), reflect.TypeFor[lauda.List](),
	} {
		m, ok := i.MethodByName("Sealed")
		if !ok || !strings.HasSuffix(m.Type.In(0).PkgPath(), "/internal/seal") {
			t.Errorf("%v can be implemented anywhere", i)
		}
	}
}

// A test double of an application embeds the interface.
type double struct{ lauda.Editor }

func (double) Text() (string, error) { return "double", nil }

var _ lauda.Editor = double{}

func TestErr(t *testing.T) {
	formats(t, func(t *testing.T, doc lauda.Editor, _ func() lauda.Editor) {
		body := bodyOf(t, doc)
		body.AddText("a")
		if err := doc.Err(); err != nil {
			t.Fatal(err)
		}
		// What is only judged at the end is not there yet.
		body.AddTable()
		if err := doc.Err(); err != nil {
			t.Fatal(err)
		}
		body.AddParagraph(lauda.ParagraphStyle{Style: "nothing"})
		first := doc.Err()
		if !errors.Is(first, lauda.ErrUnknownStyle) {
			t.Fatal(first)
		}
		if err := doc.Save(io.Discard); err != first {
			t.Error(err)
		}
	})
}
