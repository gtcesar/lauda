package docx

// Images. In Word a picture needs three things: the file in word/media, its
// type declared in [Content_Types].xml, and a relationship from the part that
// shows it. The text then holds a drawing pointing to that relationship.

import (
	"crypto/sha256"
	"fmt"
	"path"
	"slices"
	"strconv"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/document"
	"github.com/gtcesar/lauda/internal/xmltree"
)

const imageRelationship = relationships + "/image"

// defaultTextWidth is used when the document does not say the size of its page.
const defaultTextWidth = 16 * 360_000 // 16 cm

// SetImage replaces every mark ${name} with the image, keeping the text around
// it, and returns how many marks were replaced. It works in the body, headers,
// footers and notes. The data may be PNG, JPEG or GIF.
func (d *Document) SetImage(name string, data []byte, style ...lauda.ImageStyle) (int, error) {
	return d.setImage(nil, name, data, style)
}

// setImage is SetImage in the whole document or in a scope.
func (d *Document) setImage(scope *document.Scope, name string, data []byte, style []lauda.ImageStyle) (int, error) {
	picture, size, err := d.picture(data, first(style), nil)
	if err != nil {
		return 0, err
	}
	// Fail before touching anything if content cannot be created here.
	if _, _, err := d.builder(d.mainPart); err != nil {
		return 0, err
	}
	ready := func(part string) error {
		_, _, err := d.builder(part)
		return err
	}
	return d.core.ReplaceMarks(scope, name, ready, func(part string, node *xmltree.Node, before, after string, write document.Writer) error {
		b, _, err := d.builder(part)
		if err != nil {
			return err
		}
		width, height, err := picture.Size(size.place, d.widthAround(node))
		if err != nil {
			return err
		}
		drawing, err := b.drawing(picture, extent{width, height, size.place})
		if err != nil {
			return err
		}
		// A run accepts text, drawing, text: the formatting is kept for both.
		t := node.Parent()
		write(node, before)
		t.InsertAfter(drawing)
		if after != "" {
			next, content := b.el("t"), xmltree.NewText("")
			next.Append(content)
			drawing.InsertAfter(next)
			dialect{d}.Write(content, after)
		}
		return nil
	})
}

// extent is the size of a drawing on the page.
type extent struct {
	width, height lauda.Length
	place         lauda.ImageStyle // where a floating image goes
}

// picture reads an image and sizes it for the place of node, or for the end of
// the document if there is none yet.
func (d *Document) picture(data []byte, style lauda.ImageStyle, node *xmltree.Node) (document.Picture, extent, error) {
	picture, err := document.ReadPicture(data)
	if err != nil {
		return picture, extent{}, err
	}
	var room lauda.Length
	if node != nil {
		room = d.widthAround(node)
	} else {
		room = columnWidth(d.lastSection())
	}
	width, height, err := picture.Size(style, room)
	return picture, extent{width, height, style}, err
}

// textWidth is the page width without the side margins, from the last section.
func (d *Document) textWidth() lauda.Length {
	return widthOf(d.lastSection())
}

// lastSection is the w:sectPr of the last section, or nil.
func (d *Document) lastSection() *xmltree.Node {
	tree, err := d.core.Tree(d.mainPart)
	if err != nil {
		return nil
	}
	return childNamed(childNamed(tree.Root(), "body"), "sectPr")
}

// columnWidth is the width of one column of the section.
func columnWidth(section *xmltree.Node) lauda.Length {
	width := widthOf(section)
	columns := childNamed(section, "cols")
	if count := number(columns, "num"); count > 1 {
		gap := lauda.Inch(float64(number(columns, "space")) / 1440)
		if narrow := (width - gap*lauda.Length(count-1)) / lauda.Length(count); narrow > 0 {
			return narrow
		}
	}
	return width
}

// widthAround is the text width of the section a node of the body is in. A node
// elsewhere, as in a header, gets the width of the last section.
func (d *Document) widthAround(node *xmltree.Node) lauda.Length {
	for node.Parent() != nil && word(node.Parent()) != "body" {
		node = node.Parent()
	}
	body := node.Parent()
	if body == nil {
		return d.textWidth()
	}
	// The section ends at the first paragraph from here that holds a w:sectPr.
	siblings := body.Children()
	for _, sibling := range siblings[slices.Index(siblings, node):] {
		if section := sectionOf(sibling); word(sibling) == "p" && section != nil {
			return columnWidth(section)
		}
	}
	return columnWidth(d.lastSection())
}

// widthOf reads the text width of a w:sectPr, which may be missing.
func widthOf(section *xmltree.Node) lauda.Length {
	if section == nil {
		return defaultTextWidth
	}
	page, margins := childNamed(section, "pgSz"), childNamed(section, "pgMar")
	twips := number(page, "w") - number(margins, "left") - number(margins, "right")
	if twips <= 0 {
		return defaultTextWidth
	}
	return lauda.Inch(float64(twips) / 1440)
}

// store puts the image in the package, once, and links the part to it.
func (d *Document) store(source string, picture document.Picture) (id, name string, err error) {
	sum := sha256.Sum256(picture.Data)
	name = d.media[sum]
	if name == "" {
		if d.images == nil {
			d.images = map[string]int{}
		}
		folder := path.Join(path.Dir(d.mainPart), "media")
		for name == "" || d.core.Package.Taken(name) {
			d.images[picture.Extension]++
			name = fmt.Sprintf("%s/image%d.%s", folder, d.images[picture.Extension], picture.Extension)
		}
		if err := d.core.Package.Set(name, picture.Data); err != nil {
			return "", "", err
		}
		if err := d.core.Package.AddDefaultType(picture.Extension, picture.ContentType); err != nil {
			return "", "", err
		}
		if d.media == nil {
			d.media = map[[32]byte]string{}
		}
		d.media[sum] = name
	}
	id, err = d.core.Package.AddRelationship(source, imageRelationship, relative(source, name))
	return id, name, err
}

// nextDrawingID returns a number no drawing of the document uses.
func (d *Document) nextDrawingID() (int, error) {
	if d.drawingID == 0 {
		stories, err := dialect{d}.Stories()
		if err != nil {
			return 0, err
		}
		for _, name := range stories {
			tree, err := d.core.Tree(name)
			if err != nil {
				return 0, err
			}
			tree.Root().Walk(func(node *xmltree.Node) bool {
				if node.Name().Local == "docPr" {
					value, _ := node.Attr("id")
					if id, err := strconv.Atoi(value); err == nil {
						d.drawingID = max(d.drawingID, id)
					}
				}
				return true
			})
		}
	}
	d.drawingID++
	return d.drawingID, nil
}

// The parts of a drawing. The placeholders are, in order: the w prefix, width,
// height, drawing id, file name and relationship.
const (
	drawingNS     = `xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing"`
	inlineOpening = `<wp:inline ` + drawingNS + ` distT="0" distB="0" distL="0" distR="0">`
	inlineMiddle  = `<wp:docPr id="%[4]d" name="Picture %[4]d"/>`
	graphic       = `<a:graphic xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">` +
		`<a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture">` +
		`<pic:pic xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture">` +
		`<pic:nvPicPr><pic:cNvPr id="%[4]d" name="%[5]s"/><pic:cNvPicPr/></pic:nvPicPr>` +
		`<pic:blipFill><a:blip xmlns:r="` + relationships + `" r:embed="%[6]s"/><a:stretch><a:fillRect/></a:stretch></pic:blipFill>` +
		`<pic:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="%[2]d" cy="%[3]d"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></pic:spPr>` +
		`</pic:pic></a:graphicData></a:graphic>`
)

// The space between a floating image and the text beside it, in EMU.
const besideImage = 114_300

// anchorParts writes what comes before and after the size of a floating image.
func anchorParts(place lauda.ImageStyle, number int) (opening, middle string) {
	behind, beside, wrap := "0", 0, `<wp:wrapNone/>`
	switch place.Wrap {
	case lauda.WrapSquare:
		beside, wrap = besideImage, `<wp:wrapSquare wrapText="bothSides"/>`
	case lauda.WrapTopBottom:
		wrap = `<wp:wrapTopAndBottom/>`
	case lauda.WrapBehind:
		behind = "1"
	}
	horizontal, vertical := "column", "paragraph"
	if place.FromPage {
		horizontal, vertical = "page", "page"
	}
	at := func(align string, offset lauda.Length) string {
		if align != "" {
			return "<wp:align>" + align + "</wp:align>"
		}
		return "<wp:posOffset>" + strconv.FormatInt(int64(offset), 10) + "</wp:posOffset>"
	}
	across := map[lauda.Align]string{lauda.AlignLeft: "left", lauda.AlignCenter: "center", lauda.AlignRight: "right"}[place.Align]
	down := map[lauda.VAlign]string{lauda.VAlignTop: "top", lauda.VAlignMiddle: "center", lauda.VAlignBottom: "bottom"}[place.VAlign]

	// Later images are drawn over earlier ones.
	opening = fmt.Sprintf(`<wp:anchor `+drawingNS+` distT="0" distB="0" distL="%d" distR="%d" simplePos="0" `+
		`relativeHeight="%d" behindDoc="%s" locked="0" layoutInCell="1" allowOverlap="1">`+
		`<wp:simplePos x="0" y="0"/><wp:positionH relativeFrom="%s">%s</wp:positionH>`+
		`<wp:positionV relativeFrom="%s">%s</wp:positionV>`,
		beside, beside, 251_658_240+number, behind, horizontal, at(across, place.X), vertical, at(down, place.Y))
	return opening, wrap + inlineMiddle
}

// drawing stores the image and builds the w:drawing that shows it. Every value
// placed in the template is a number or a name made by this package.
func (b *builder) drawing(picture document.Picture, size extent) (*xmltree.Node, error) {
	id, name, err := b.doc.store(b.part, picture)
	if err != nil {
		return nil, err
	}
	number, err := b.doc.nextDrawingID()
	if err != nil {
		return nil, err
	}
	opening, middle, closing := inlineOpening, inlineMiddle, "</wp:inline>"
	if size.place.Wrap != lauda.WrapInline {
		opening, middle = anchorParts(size.place, number)
		closing = "</wp:anchor>"
	}
	tree, err := xmltree.Parse(fmt.Appendf(nil,
		"<%[1]sdrawing>"+opening+`<wp:extent cx="%[2]d" cy="%[3]d"/>`+middle+graphic+closing+"</%[1]sdrawing>",
		b.prefix, size.width, size.height, number, path.Base(name), id))
	if err != nil {
		return nil, err
	}
	return tree.Root(), nil
}

// AddImage appends a paragraph with one image.
func (c *container) AddImage(data []byte, style ...lauda.ImageStyle) lauda.Paragraph {
	return c.AddParagraph().AddImage(data, style...)
}

// AddImage appends a run holding an image. Like the other builder methods, a
// problem is reported when the document is saved.
func (p *paragraph) AddImage(data []byte, style ...lauda.ImageStyle) lauda.Paragraph {
	p.doc.core.Writing(p.node)
	picture, size, err := p.doc.picture(data, first(style), p.node)
	if err != nil {
		p.doc.core.Fail(err)
		return p
	}
	drawing, err := p.drawing(picture, size)
	if err != nil {
		p.doc.core.Fail(err)
		return p
	}
	run := p.el("r")
	run.Append(drawing)
	p.node.Append(run)
	p.doc.core.Changed(p.part)
	return p
}
