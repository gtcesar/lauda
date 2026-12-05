package document

// Small rules both formats apply when creating content.

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/xmltree"
)

// First returns the optional argument, or the zero value.
func First[T any](values []T) T {
	var zero T
	if len(values) > 0 {
		return values[0]
	}
	return zero
}

// InsertAfterAny puts node after the elements named in predecessors, which are
// the ones the schema places before it.
func InsertAfterAny(parent, node *xmltree.Node, predecessors []string) {
	for _, child := range parent.Children() {
		if child.Kind() == xmltree.ElementKind && !slices.Contains(predecessors, child.Name().Local) {
			child.InsertBefore(node)
			return
		}
	}
	parent.Append(node)
}

// Color checks RRGGBB, with or without "#", and returns it in upper case.
func Color(value string) (string, error) {
	hex := strings.ToUpper(strings.TrimPrefix(value, "#"))
	if _, err := strconv.ParseUint(hex, 16, 32); err != nil || len(hex) != 6 {
		return "", fmt.Errorf("%w: colour %q", lauda.ErrInvalidStyle, value)
	}
	return hex, nil
}

// CheckPage refuses a page setup that cannot be written.
func CheckPage(style lauda.PageStyle) error {
	lengths := []lauda.Length{style.HeaderDistance, style.FooterDistance, style.Size.Width, style.Size.Height}
	if m := style.Margins; m != nil {
		lengths = append(lengths, m.Top, m.Right, m.Bottom, m.Left)
	}
	if slices.ContainsFunc(lengths, func(l lauda.Length) bool { return l < 0 }) || style.FirstNumber < 0 {
		return fmt.Errorf("%w: negative page value", lauda.ErrInvalidStyle)
	}
	if (style.Size.Width == 0) != (style.Size.Height == 0) {
		return fmt.Errorf("%w: paper needs width and height", lauda.ErrInvalidStyle)
	}
	return nil
}
