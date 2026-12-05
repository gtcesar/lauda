package lauda_test

import (
	"image"
	"strings"
	"testing"

	"github.com/gtcesar/lauda"
)

// Thousands of marks in one paragraph: it is read once, not once for each.
func TestCostOfManyMarksInAParagraph(t *testing.T) {
	const count = 2400
	picture := pngBytes(t, image.NewRGBA(image.Rect(0, 0, 4, 4)))
	for name, replace := range map[string]func(doc lauda.Editor) (int, error){
		"inline": func(doc lauda.Editor) (int, error) {
			return doc.SetInline("x", func(p lauda.Paragraph) { p.AddText("X") })
		},
		"image": func(doc lauda.Editor) (int, error) { return doc.SetImage("x", picture) },
	} {
		formats(t, func(t *testing.T, doc lauda.Editor, _ func() lauda.Editor) {
			bodyOf(t, doc).AddText(strings.Repeat("${x} ", count))
			var n int
			var err error
			used := allocated(func() { n, err = replace(doc) })
			if n != count || err != nil {
				t.Fatalf("%s: %d, %v", name, n, err)
			}
			if used > 150 {
				t.Errorf("%s: %.0f MB", name, used)
			}
		})
	}
}

// Marks that share a stretch of text, go across two and have spaces, tabs and
// line breaks around them.
func TestManyMarksKeepTheTextAround(t *testing.T) {
	for _, how := range []string{"inline", "image"} {
		for name, doc := range blankEditors(t) {
			p := template(t, doc).AddText("a  ${x}\t b ${y} ${x}${x}\n  ${")
			p.AddText("x} c ${x", lauda.TextStyle{Bold: true})
			p.AddText("}  ${x}  d ", lauda.TextStyle{Italic: true})
			doc = reopen(t, doc)
			var n int
			var err error
			want := "a  [\t b ${y} [[\n  [ c [  [  d "
			if how == "inline" {
				n, err = doc.SetInline("x", func(p lauda.Paragraph) { p.AddText("[") })
			} else {
				n, err = doc.SetImage("x", pngBytes(t, image.NewRGBA(image.Rect(0, 0, 4, 4))))
				want = strings.ReplaceAll(want, "[", "")
			}
			if n != 6 || err != nil {
				t.Errorf("%s %s: %d, %v", how, name, n, err)
			}
			if got := read(t, reopen(t, doc)); got != want {
				t.Errorf("%s %s: %q, want %q", how, name, got, want)
			}
		}
	}
}
