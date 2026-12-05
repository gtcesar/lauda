package odt

// Lists. In OpenDocument the items are nested inside text:list elements, one
// list inside an item for each level.

import (
	"fmt"
	"github.com/gtcesar/lauda/internal/seal"
	"strconv"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/document"
	"github.com/gtcesar/lauda/internal/xmltree"
)

// What repeats every three levels.
var (
	bulletSymbols = [3]string{"•", "◦", "▪"}
	numberFormats = [3]string{"1", "a", "i"}
)

type list struct {
	seal.Seal
	container *container
	style     lauda.ListStyle
	name      string        // list style, created with the first item
	root      *xmltree.Node // the text:list being filled
}

// AddList starts a list. Items are added where the container is writing.
func (c *container) AddList(style ...lauda.ListStyle) lauda.List {
	return &list{container: c, style: document.First(style)}
}

// AddItem appends an item to the list.
func (l *list) AddItem(level ...int) lauda.Paragraph {
	c := l.container
	depth := document.First(level)
	if depth < 0 || depth > 8 {
		c.doc.core.Fail(fmt.Errorf("%w: list level %d", lauda.ErrInvalidStyle, depth))
		depth = 0
	}
	if l.name == "" {
		l.newStyle()
	}
	if c.doc.core.Stale(l.root) {
		l.root = nil // removed: counting starts again
	}
	// Something else was added after the list: open another one that goes on
	// counting.
	var opened *xmltree.Node
	if l.root == nil || c.last() != l.root {
		opened = c.el("text:list", "text:style-name", l.name)
		if l.root != nil {
			// Naming the list, not just "the previous one", which may be another.
			id, ok := l.root.Attr("xml:id")
			if !ok {
				id = c.doc.newName("LListId")
				l.root.SetAttr("xml:id", id)
			}
			opened.SetAttr("text:continue-list", id)
		}
		l.root = opened
	}

	current := l.root
	for range depth {
		item := lastChild(current, "text:list-item")
		if item == nil {
			item = c.el("text:list-item")
			current.Append(item)
		}
		nested := lastChild(item, "text:list")
		if nested == nil {
			nested = c.el("text:list")
			item.Append(nested)
		}
		current = nested
	}
	item, p := c.el("text:list-item"), c.el("text:p")
	item.Append(p)
	current.Append(item)
	// Added once it has the item, so that it can start a new section.
	if opened != nil {
		c.add(opened)
	}
	c.doc.core.Changed(c.part)
	return &paragraph{builder: c.builder, node: p}
}

// lastChild returns the last element child, if it has this name.
func lastChild(node *xmltree.Node, name string) *xmltree.Node {
	children := node.Children()
	for i := len(children) - 1; i >= 0; i-- {
		if children[i].Kind() == xmltree.ElementKind {
			if children[i].Is(name) {
				return children[i]
			}
			break
		}
	}
	return nil
}

// newStyle writes the format of the levels of the list.
func (l *list) newStyle() {
	c := l.container
	if l.style.Start < 0 || (l.style.Kind != lauda.Bullets && l.style.Kind != lauda.Numbers) {
		c.doc.core.Fail(fmt.Errorf("%w: list", lauda.ErrInvalidStyle))
	}
	l.name = c.doc.newName("LList")
	style := c.el("text:list-style", "style:name", l.name)
	for depth := range 9 {
		number := strconv.Itoa(depth + 1)
		var level *xmltree.Node
		if l.style.Kind == lauda.Numbers {
			level = c.el("text:list-level-style-number", "text:level", number,
				"style:num-format", numberFormats[depth%3], "style:num-suffix", ".")
			if depth == 0 && l.style.Start > 0 {
				level.SetAttr("text:start-value", strconv.Itoa(l.style.Start))
			}
		} else {
			level = c.el("text:list-level-style-bullet", "text:level", number, "text:bullet-char", bulletSymbols[depth%3])
		}
		// Half an inch per level, with the symbol hanging a quarter to the left.
		props := c.el("style:list-level-properties", "text:list-level-position-and-space-mode", "label-alignment")
		indent := centimetres(lauda.Inch(0.5 * float64(depth+1)))
		props.Append(c.el("style:list-level-label-alignment", "text:label-followed-by", "listtab",
			"text:list-tab-stop-position", indent, "fo:text-indent", "-0.635cm", "fo:margin-left", indent))
		level.Append(props)
		style.Append(level)
	}
	c.automatic().Append(style)
	c.doc.core.Changed(c.part)
}
