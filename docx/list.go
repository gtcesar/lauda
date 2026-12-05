package docx

// Lists. In Word a list item is an ordinary paragraph that points to a
// numbering in word/numbering.xml: a w:num, which uses a w:abstractNum with the
// format of each of the nine levels.

import (
	"fmt"
	"github.com/gtcesar/lauda/internal/seal"
	"slices"
	"strconv"
	"strings"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/document"
	"github.com/gtcesar/lauda/internal/xmltree"
)

const numberingType = "application/vnd.openxmlformats-officedocument.wordprocessingml.numbering+xml"

type list struct {
	seal.Seal
	container *container
	style     lauda.ListStyle
	number    string // id of the w:num, created with the first item
}

// AddList starts a list. Items are added where the container is writing.
func (c *container) AddList(style ...lauda.ListStyle) lauda.List {
	asked := first(style)
	if err := document.CheckList(asked); err != nil {
		c.doc.core.Fail(err)
		asked = lauda.ListStyle{}
	}
	return &list{container: c, style: asked}
}

// AddItem appends an item to the list.
func (l *list) AddItem(level ...int) lauda.Paragraph {
	c := l.container
	depth := first(level)
	if depth < 0 || depth > 8 {
		c.doc.core.Fail(fmt.Errorf("%w: list level %d", lauda.ErrInvalidStyle, depth))
		depth = 0
	}
	item := c.AddParagraph().(*paragraph)
	if l.number == "" {
		number, err := c.doc.newNumbering(l.style)
		if err != nil {
			c.doc.core.Fail(err)
			return item
		}
		l.number = number
	}
	numbering := c.el("numPr")
	numbering.Append(c.el("ilvl", "val", strconv.Itoa(depth)), c.el("numId", "val", l.number))
	// The empty paragraph of a cell may already have properties.
	props := childNamed(item.node, "pPr")
	if props == nil {
		props = c.el("pPr")
		item.node.Prepend(props)
	}
	if old := childNamed(props, "numPr"); old != nil {
		old.ReplaceWith(numbering)
	} else {
		document.InsertAfterAny(props, numbering, paragraphOrder[:slices.Index(paragraphOrder, "numPr")])
	}
	return item
}

// newNumbering adds the definition of one list and returns its number.
func (d *Document) newNumbering(style lauda.ListStyle) (string, error) {
	if err := document.CheckList(style); err != nil {
		return "", err
	}
	part, err := d.linkedPart("numbering", numberingType, true)
	if err != nil {
		return "", err
	}
	b, root, err := d.builder(part)
	if err != nil {
		return "", err
	}

	// New ids come after the highest ones in use.
	abstractID, numberID := 0, 1
	for _, node := range root.Children() {
		switch word(node) {
		case "abstractNum":
			abstractID = max(abstractID, number(node, "abstractNumId")+1)
		case "num":
			numberID = max(numberID, number(node, "numId")+1)
		}
	}

	abstract := b.el("abstractNum", "abstractNumId", strconv.Itoa(abstractID))
	abstract.Append(b.el("multiLevelType", "val", "hybridMultilevel"))
	for depth := range 9 {
		abstract.Append(b.level(style, depth))
	}
	num := b.el("num", "numId", strconv.Itoa(numberID))
	num.Append(b.el("abstractNumId", "val", strconv.Itoa(abstractID)))

	// The schema wants every w:abstractNum before the first w:num.
	document.InsertAfterAny(root, abstract, []string{"numPicBullet", "abstractNum"})
	document.InsertAfterAny(root, num, []string{"numPicBullet", "abstractNum", "num"})
	d.core.Changed(part)
	return strconv.Itoa(numberID), nil
}

// level describes one depth of a list.
func (b *builder) level(style lauda.ListStyle, depth int) *xmltree.Node {
	l := document.Level(style, depth)
	format, text := "bullet", l.Bullet
	if l.Bullet == "" {
		format = pageNumberFormats[l.Format]
		own := "%" + strconv.Itoa(depth+1)
		if l.Outer > 0 {
			var all []string
			for i := depth - l.Outer; i <= depth; i++ {
				all = append(all, "%"+strconv.Itoa(i+1))
			}
			own = strings.Join(all, ".")
		}
		text = l.Before + own + l.After
	}
	level := b.el("lvl", "ilvl", strconv.Itoa(depth))
	props := b.el("pPr")
	props.Append(b.el("ind", "left", twips(l.Indent), "hanging", twips(l.Hanging)))
	level.Append(
		b.el("start", "val", strconv.Itoa(l.Start)),
		b.el("numFmt", "val", format),
		b.el("lvlText", "val", text),
		b.el("lvlJc", "val", "left"),
		props,
	)
	return level
}
