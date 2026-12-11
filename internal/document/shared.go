package document

// Small rules both formats apply when creating content.

import (
	"cmp"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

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
	if style.Columns < 0 || style.Columns > maxColumns || style.ColumnGap < 0 {
		return fmt.Errorf("%w: %d columns, gap %d", lauda.ErrInvalidStyle, style.Columns, style.ColumnGap)
	}
	if style.NumberFormat < lauda.FormatDefault || style.NumberFormat > lauda.FormatUpperLetter {
		return fmt.Errorf("%w: number format %d", lauda.ErrInvalidStyle, style.NumberFormat)
	}
	if style.VAlign < lauda.VAlignDefault || style.VAlign > lauda.VAlignBottom {
		return fmt.Errorf("%w: vertical alignment %d", lauda.ErrInvalidStyle, style.VAlign)
	}
	if style.Orientation < lauda.OrientationDefault || style.Orientation > lauda.Landscape {
		return fmt.Errorf("%w: orientation %d", lauda.ErrInvalidStyle, style.Orientation)
	}
	return checkBorders(style.Borders)
}

// The limit of Word for the columns of a page.
const maxColumns = 45

// DefaultColumnGap is the space between columns when none is said.
var DefaultColumnGap = lauda.Inch(0.5)

// Largest font size accepted, in points: the limit of Word.
const maxSize = 1638

// The limit of Word for the space between letters: 1584 points.
const maxLetterSpacing = lauda.Length(20_116_800)

// A language and, optionally, a country: "pt-BR", "en".
var language = regexp.MustCompile(`^[A-Za-z]{2,3}(-([A-Za-z]{2}|[0-9]{3}))?$`)

// Language splits a language already checked into its code and its country, "" if
// none, in the usual case of each.
func Language(value string) (code, country string) {
	code, country, _ = strings.Cut(value, "-")
	return strings.ToLower(code), strings.ToUpper(country)
}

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
	if style.Strike && style.DoubleStrike {
		return fmt.Errorf("%w: single and double strike together", lauda.ErrInvalidStyle)
	}
	if style.UnderlineStyle < lauda.UnderlineDefault || style.UnderlineStyle > lauda.UnderlineWords {
		return fmt.Errorf("%w: underline style %d", lauda.ErrInvalidStyle, style.UnderlineStyle)
	}
	if style.LetterSpacing < -maxLetterSpacing || style.LetterSpacing > maxLetterSpacing {
		return fmt.Errorf("%w: letter spacing outside 1584 points", lauda.ErrInvalidStyle)
	}
	if style.Language != "" && !language.MatchString(style.Language) {
		return fmt.Errorf("%w: language %q", lauda.ErrInvalidStyle, style.Language)
	}
	return nil
}

// Limits of Word for the width of a border and for the spacing of lines.
const (
	minBorder   = lauda.Length(3_175)   // a quarter of a point
	maxBorder   = lauda.Length(152_400) // 12 points
	maxSpacing  = 132
	defaultLine = lauda.Length(6_350) // half a point
)

// CheckParagraph refuses formatting of a paragraph that cannot be written.
func CheckParagraph(style lauda.ParagraphStyle) error {
	refuse := func(format string, args ...any) error {
		return fmt.Errorf("%w: "+format, append([]any{lauda.ErrInvalidStyle}, args...)...)
	}
	if style.Align < lauda.AlignDefault || style.Align > lauda.AlignJustify {
		return refuse("alignment %d", style.Align)
	}
	if style.SpaceBefore < 0 || style.SpaceAfter < 0 {
		return refuse("negative space around a paragraph")
	}
	if style.NoSpaceBefore && style.SpaceBefore != 0 || style.NoSpaceAfter && style.SpaceAfter != 0 {
		return refuse("both a space and no space on one side of a paragraph")
	}
	if !(style.LineSpacing >= 0 && style.LineSpacing <= maxSpacing) {
		return refuse("line spacing %v", style.LineSpacing)
	}
	for _, tab := range style.Tabs {
		switch {
		case tab.Position <= 0:
			return refuse("tab stop without a position")
		case tab.Align < lauda.TabLeft || tab.Align > lauda.TabDecimal:
			return refuse("tab alignment %d", tab.Align)
		case tab.Leader < lauda.LeaderNone || tab.Leader > lauda.LeaderLine:
			return refuse("tab leader %d", tab.Leader)
		}
	}
	if err := checkBorders(style.Borders); err != nil {
		return err
	}
	if style.Background != "" {
		if _, err := Color(style.Background); err != nil {
			return err
		}
	}
	return nil
}

func checkBorders(b lauda.Borders) error {
	for _, border := range []lauda.Border{b.Top, b.Bottom, b.Left, b.Right} {
		if err := checkBorder(border); err != nil {
			return err
		}
	}
	return nil
}

func checkBorder(b lauda.Border) error {
	switch {
	case b.None && (b.Width != 0 || b.Color != ""):
		return fmt.Errorf("%w: a border that is none and has a line", lauda.ErrInvalidStyle)
	case b.Width != 0 && (b.Width < minBorder || b.Width > maxBorder):
		return fmt.Errorf("%w: border width outside 0.25 to 12 points", lauda.ErrInvalidStyle)
	case b.Color != "":
		_, err := Color(b.Color)
		return err
	}
	return nil
}

// Line completes a border that is to be drawn: half a point and black when not
// said. The colour is empty for black.
func Line(b lauda.Border) (width lauda.Length, color string) {
	if width = b.Width; width == 0 {
		width = defaultLine
	}
	color, _ = Color(b.Color)
	return width, color
}

// Unstyled reports a paragraph style that asks for nothing.
func Unstyled(style lauda.ParagraphStyle) bool {
	return reflect.ValueOf(style).IsZero()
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

// CheckTableStyle refuses formatting of a table that cannot be written.
func CheckTableStyle(style lauda.TableStyle) error {
	if style.Width < 0 || style.Align < lauda.AlignDefault || style.Align > lauda.AlignRight {
		return fmt.Errorf("%w: table width or alignment", lauda.ErrInvalidStyle)
	}
	return nil
}

// CheckRow refuses formatting of a row that cannot be written.
func CheckRow(style lauda.RowStyle) error {
	if style.Height < 0 || (style.ExactHeight && style.Height == 0) {
		return fmt.Errorf("%w: row height", lauda.ErrInvalidStyle)
	}
	return nil
}

// CheckCell refuses formatting of a cell that cannot be written.
func CheckCell(style lauda.CellStyle) error {
	if style.ColSpan < 0 || style.RowSpan < 0 {
		return fmt.Errorf("%w: negative cell span", lauda.ErrInvalidStyle)
	}
	if m := style.Margins; m != nil && min(m.Top, m.Right, m.Bottom, m.Left) < 0 {
		return fmt.Errorf("%w: negative cell margin", lauda.ErrInvalidStyle)
	}
	if style.VAlign < lauda.VAlignDefault || style.VAlign > lauda.VAlignBottom {
		return fmt.Errorf("%w: vertical alignment %d", lauda.ErrInvalidStyle, style.VAlign)
	}
	if style.Direction < lauda.TextHorizontal || style.Direction > lauda.TextTopToBottom {
		return fmt.Errorf("%w: text direction %d", lauda.ErrInvalidStyle, style.Direction)
	}
	return checkBorders(style.Borders)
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

// Depths a list may have.
const listDepths = 9

// CheckList refuses a list that cannot be written.
func CheckList(style lauda.ListStyle) error {
	refuse := func(format string, args ...any) error {
		return fmt.Errorf("%w: "+format, append([]any{lauda.ErrInvalidStyle}, args...)...)
	}
	if style.Start < 0 || (style.Kind != lauda.Bullets && style.Kind != lauda.Numbers) {
		return refuse("list")
	}
	if len(style.Levels) > listDepths {
		return refuse("list of %d levels", len(style.Levels))
	}
	for depth, level := range style.Levels {
		numbered := level.Format != lauda.FormatDefault || level.Pattern != "" || level.Parents || level.Start != 0
		switch {
		case level.Format < lauda.FormatDefault || level.Format > lauda.FormatUpperLetter:
			return refuse("number format %d", level.Format)
		case level.Start < 0 || level.Indent < 0 || level.Hanging < 0:
			return refuse("negative start, indent or hanging of a list level")
		case level.Hanging > cmp.Or(level.Indent, defaultIndent(depth)):
			return refuse("hanging of a list level larger than its indent")
		case level.Bullet != "" && (numbered || utf8.RuneCountInString(level.Bullet) != 1):
			return refuse("bullet %q: one character, in a level without numbers", level.Bullet)
		case level.Pattern != "" && strings.Count(level.Pattern, "%") != 1:
			return refuse("pattern %q needs one %%", level.Pattern)
		}
	}
	if style.Start > 1 && Level(style, 0).Bullet != "" {
		return refuse("a list that starts with a symbol has no first number")
	}
	return nil
}

// ListLevel is one depth of a list with everything decided.
type ListLevel struct {
	Bullet        string // "" for a numbered level
	Format        lauda.NumberFormat
	Before, After string // text around the number
	// Outer is how many numbers of the levels around come first. They stop at a
	// level that has a symbol, which gives no number.
	Outer  int
	Start  int
	Indent lauda.Length
	// Hanging is how far left of the text the symbol starts.
	Hanging lauda.Length
}

// Symbols and numbers that repeat every three levels.
var (
	bullets = [3]string{"•", "◦", "▪"}
	numbers = [3]lauda.NumberFormat{lauda.FormatDecimal, lauda.FormatLowerLetter, lauda.FormatLowerRoman}
)

// defaultIndent is where the text of a depth starts when no indent is asked.
func defaultIndent(depth int) lauda.Length { return lauda.Inch(0.5 * float64(depth+1)) }

// Level is the depth, from 0, of a list already checked.
func Level(style lauda.ListStyle, depth int) ListLevel {
	var asked lauda.ListLevel
	if depth < len(style.Levels) {
		asked = style.Levels[depth]
	}
	level := ListLevel{Indent: cmp.Or(asked.Indent, defaultIndent(depth)), Start: 1}
	// A quarter of an inch, but never out of the margin.
	level.Hanging = cmp.Or(asked.Hanging, min(lauda.Inch(0.25), level.Indent))
	numbered := asked.Format != lauda.FormatDefault || asked.Pattern != "" || asked.Parents || asked.Start != 0
	if asked.Bullet != "" || (!numbered && style.Kind == lauda.Bullets) {
		level.Bullet = cmp.Or(asked.Bullet, bullets[depth%3])
		return level
	}
	level.Format = cmp.Or(asked.Format, numbers[depth%3])
	level.Before, level.After, _ = strings.Cut(cmp.Or(asked.Pattern, "%."), "%")
	for asked.Parents && level.Outer < depth && Level(style, depth-1-level.Outer).Bullet == "" {
		level.Outer++
	}
	if depth == 0 && style.Start > 0 {
		level.Start = style.Start
	}
	level.Start = cmp.Or(asked.Start, level.Start)
	return level
}
