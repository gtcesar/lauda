package document

// How template marks are written: ${name}, or what the caller chose.

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/gtcesar/lauda"
)

// With the usual delimiters the name may hold any character but braces and "$".
var usualMark = regexp.MustCompile(`\$\{([^{}$]+)\}`)

type delimiters struct{ opening, closing string }

func newDelimiters(opening, closing string) (delimiters, error) {
	for _, d := range []string{opening, closing} {
		if d == "" || strings.ContainsAny(d, "\n\r\t"+Barrier) {
			return delimiters{}, fmt.Errorf("%w: delimiter %q of a mark", lauda.ErrInvalidReference, d)
		}
	}
	return delimiters{opening, closing}, nil
}

// mark writes the mark of a name.
func (d delimiters) mark(name string) string { return d.opening + name + d.closing }

// find returns, for each mark of the text, where it begins and ends and where
// its name begins and ends, as regexp does. The name is never empty, and the
// opening delimiter is the one nearest to the closing one.
func (d delimiters) find(text string) [][]int {
	if d.opening == "${" && d.closing == "}" {
		return usualMark.FindAllStringSubmatchIndex(text, -1)
	}
	var found [][]int
	for from := 0; ; {
		begin := strings.Index(text[from:], d.opening)
		if begin < 0 {
			return found
		}
		name := from + begin + len(d.opening)
		length := strings.Index(text[name:], d.closing)
		if length < 0 {
			return found
		}
		if inner := strings.LastIndex(text[name:name+length], d.opening); inner >= 0 {
			name += inner + len(d.opening)
			length -= inner + len(d.opening)
		}
		end := name + length + len(d.closing)
		if length > 0 {
			found = append(found, []int{name - len(d.opening), end, name, name + length})
		}
		from = end
	}
}

// markName accepts a name written with or without the delimiters.
func (b *Base) markName(name string) string {
	if inner, ok := strings.CutPrefix(name, b.delimiters.opening); ok {
		if inner, ok = strings.CutSuffix(inner, b.delimiters.closing); ok {
			return inner
		}
	}
	return name
}
