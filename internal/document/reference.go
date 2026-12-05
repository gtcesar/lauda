package document

// Rules both formats apply to links, bookmarks and tables of contents.

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode"

	"github.com/gtcesar/lauda"
)

// The strictest rule of the editors for bookmark names.
var bookmarkName = regexp.MustCompile(`^\p{L}[\p{L}\p{N}_]{0,39}$`)

// CheckBookmark refuses a name an editor would not accept.
func CheckBookmark(name string) error {
	if !bookmarkName.MatchString(name) {
		return fmt.Errorf("%w: bookmark %q", lauda.ErrInvalidReference, name)
	}
	return nil
}

// Link reads the target of a link. "#name" points to a bookmark, returned in
// anchor; anything else is an external address, returned in address.
func Link(target string) (anchor, address string, err error) {
	if name, ok := strings.CutPrefix(target, "#"); ok {
		if name == "" || strings.ContainsFunc(name, unicode.IsSpace) {
			return "", "", fmt.Errorf("%w: link %q", lauda.ErrInvalidReference, target)
		}
		return name, "", nil
	}
	// A space inside an address makes Word reject the whole file.
	address = strings.ReplaceAll(strings.TrimSpace(target), " ", "%20")
	if _, err := url.Parse(address); err != nil || address == "" {
		return "", "", fmt.Errorf("%w: link %q", lauda.ErrInvalidReference, target)
	}
	return "", address, nil
}

// Levels fills the defaults of a table of contents and checks them.
func Levels(style lauda.TOCStyle) (lauda.TOCStyle, error) {
	if style.MinLevel == 0 {
		style.MinLevel = 1
	}
	if style.MaxLevel == 0 {
		style.MaxLevel = max(3, style.MinLevel)
	}
	if style.MinLevel < 1 || style.MaxLevel > 9 || style.MinLevel > style.MaxLevel {
		return style, fmt.Errorf("%w: table of contents of levels %d to %d", lauda.ErrInvalidStyle, style.MinLevel, style.MaxLevel)
	}
	return style, nil
}
