package lauda_test

import (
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
		{reflect.TypeFor[*docx.Document](), []string{"ContentType", "Controls", "MainPart", "Relationships", "SetControl"}},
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
