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

// Largest font size accepted, in points: the limit of Word.
const maxSize = 1638

// CheckText refuses formatting of text that cannot be written.
func CheckText(style lauda.TextStyle) error {
	// "!(a && b)" also catches NaN, which fails every comparison.
	if !(style.Size >= 0 && style.Size <= maxSize) {
		return fmt.Errorf("%w: font size %v", lauda.ErrInvalidStyle, style.Size)
	}
	for _, color := range []string{style.Color, style.Background} {
		if color != "" {
			if _, err := Color(color); err != nil {
				return err
			}
		}
	}
	if style.Position < lauda.PositionDefault || style.Position > lauda.Subscript {
		return fmt.Errorf("%w: text position %d", lauda.ErrInvalidStyle, style.Position)
	}
	if style.Caps && style.SmallCaps {
		return fmt.Errorf("%w: caps and small caps together", lauda.ErrInvalidStyle)
	}
	return nil
}

// CheckParagraph refuses formatting of a paragraph that cannot be written.
func CheckParagraph(style lauda.ParagraphStyle) error {
	if style.SpaceBefore < 0 || style.SpaceAfter < 0 {
		return fmt.Errorf("%w: negative space around a paragraph", lauda.ErrInvalidStyle)
	}
	return nil
}

// CheckNamed refuses the formatting of a named style before anything changes.
func CheckNamed(style lauda.NamedStyle) error {
	if !style.Character {
		if err := CheckParagraph(style.Paragraph); err != nil {
			return err
		}
	}
	return CheckText(style.Text)
}

// CheckSpans refuses a cell that covers a negative number of places.
func CheckSpans(style lauda.CellStyle) error {
	if style.ColSpan < 0 || style.RowSpan < 0 {
		return fmt.Errorf("%w: negative cell span", lauda.ErrInvalidStyle)
	}
	return nil
}

// CheckTable refuses a table without rows, or with a row without cells. The
// names are the ones each format gives to a row and to what fills it.
func CheckTable(table *xmltree.Node, row string, cells ...string) error {
	rows, empty := 0, false
	var walk func(node *xmltree.Node)
	walk = func(node *xmltree.Node) {
		for _, child := range node.Children() {
			if child.Kind() != xmltree.ElementKind {
				continue
			}
			if child.Name().Local != row {
				if child.Name().Local != "tbl" && child.Name().Local != "table" {
					walk(child) // rows may be grouped, as header rows are
				}
				continue
			}
			rows++
			if !slices.ContainsFunc(child.Children(), func(c *xmltree.Node) bool {
				return c.Kind() == xmltree.ElementKind && slices.Contains(cells, c.Name().Local)
			}) {
				empty = true
			}
		}
	}
	walk(table)
	if rows == 0 || empty {
		return fmt.Errorf("%w: table without cells", lauda.ErrInvalidStyle)
	}
	return nil
}
