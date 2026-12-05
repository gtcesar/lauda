package odt

// Images: the file goes to Pictures/, is declared in the manifest, and the text
// holds a frame pointing to it by its path.

import (
	"crypto/sha256"
	"fmt"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/document"
	"github.com/gtcesar/lauda/internal/xmltree"
)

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
		room = d.lastColumnWidth()
	}
	width, height, err := picture.Size(style, room)
	return picture, extent{width, height, style}, err
}

// store puts the image in the package once and returns its path.
func (d *Document) store(picture document.Picture) (string, error) {
	sum := sha256.Sum256(picture.Data)
	if name := d.media[sum]; name != "" {
		return name, nil
	}
	if d.images == nil {
		d.images = map[string]int{}
	}
	name := ""
	for name == "" || d.core.Package.Taken(name) {
		d.images[picture.Extension]++
		name = fmt.Sprintf("Pictures/image%d.%s", d.images[picture.Extension], picture.Extension)
	}
	if err := d.core.Package.Set(name, picture.Data); err != nil {
		return "", err
	}
	if err := d.core.Package.AddManifestEntry(name, picture.ContentType); err != nil {
		return "", err
	}
	if d.media == nil {
		d.media = map[[32]byte]string{}
	}
	d.media[sum] = name
	return name, nil
}

// frame stores the image and builds the draw:frame that shows it in the line.
func (b *builder) frame(picture document.Picture, size extent) (*xmltree.Node, error) {
	name, err := b.doc.store(picture)
	if err != nil {
		return nil, err
	}
	frame := b.el("draw:frame", "draw:name", b.doc.newName("Picture"), "text:anchor-type", "as-char",
		"svg:width", centimetres(size.width), "svg:height", centimetres(size.height))
	frame.Append(b.el("draw:image", "xlink:href", name, "xlink:type", "simple",
		"xlink:show", "embed", "xlink:actuate", "onLoad"))
	if size.place.Wrap != lauda.WrapInline {
		b.float(frame, size.place)
	}
	return frame, nil
}

// float takes a frame out of the line and puts it where asked.
func (b *builder) float(frame *xmltree.Node, place lauda.ImageStyle) {
	from := "paragraph"
	if place.FromPage {
		from = "page"
	}
	props := b.el("style:graphic-properties", "style:horizontal-rel", from, "style:vertical-rel", from)

	if value, ok := map[lauda.Align]string{lauda.AlignLeft: "left", lauda.AlignCenter: "center", lauda.AlignRight: "right"}[place.Align]; ok {
		props.SetAttr("style:horizontal-pos", value)
	} else {
		props.SetAttr("style:horizontal-pos", "from-left")
		frame.SetAttr("svg:x", centimetres(place.X))
	}
	if value, ok := map[lauda.VAlign]string{lauda.VAlignTop: "top", lauda.VAlignMiddle: "middle", lauda.VAlignBottom: "bottom"}[place.VAlign]; ok {
		props.SetAttr("style:vertical-pos", value)
	} else {
		props.SetAttr("style:vertical-pos", "from-top")
		frame.SetAttr("svg:y", centimetres(place.Y))
	}

	switch place.Wrap {
	case lauda.WrapSquare:
		props.SetAttr("style:wrap", "parallel")
		props.SetAttr("style:number-wrapped-paragraphs", "no-limit")
		beside := centimetres(lauda.Cm(0.32))
		props.SetAttr("fo:margin-left", beside)
		props.SetAttr("fo:margin-right", beside)
	case lauda.WrapTopBottom:
		props.SetAttr("style:wrap", "none")
	default:
		through := "foreground"
		if place.Wrap == lauda.WrapBehind {
			through = "background"
		}
		props.SetAttr("style:wrap", "run-through")
		props.SetAttr("style:run-through", through)
	}
	frame.SetAttr("text:anchor-type", "paragraph")
	frame.SetAttr("draw:style-name", b.auto("graphic", "", []*xmltree.Node{props}))
}

// AddImage appends an image to the line. A problem is reported on Save.
func (p *paragraph) AddImage(data []byte, style ...lauda.ImageStyle) lauda.Paragraph {
	p.doc.core.Writing(p.node)
	picture, size, err := p.doc.picture(data, document.First(style), p.node)
	if err == nil {
		var frame *xmltree.Node
		if frame, err = p.frame(picture, size); err == nil {
			p.node.Append(frame)
			p.doc.core.Changed(p.part)
		}
	}
	if err != nil {
		p.doc.core.Fail(err)
	}
	return p
}

// SetImage replaces every mark ${name} with the image, keeping the text around
// it, and returns how many marks were replaced.
func (d *Document) SetImage(name string, data []byte, style ...lauda.ImageStyle) (int, error) {
	return d.setImage(nil, name, data, style)
}

// setImage is SetImage in the whole document or in a scope.
func (d *Document) setImage(scope *document.Scope, name string, data []byte, style []lauda.ImageStyle) (int, error) {
	picture, size, err := d.picture(data, document.First(style), nil)
	if err != nil {
		return 0, err
	}
	if _, err := d.builder(contentName); err != nil {
		return 0, err
	}
	ready := func(part string) error {
		_, err := d.builder(part)
		return err
	}
	return d.core.ReplaceMarks(scope, name, ready, func(part string, node *xmltree.Node, before, after string, write document.Writer) error {
		b, err := d.builder(part)
		if err != nil {
			return err
		}
		width, height, err := picture.Size(size.place, d.widthAround(node))
		if err != nil {
			return err
		}
		frame, err := b.frame(picture, extent{width, height, size.place})
		if err != nil {
			return err
		}
		tail := xmltree.NewText("")
		node.InsertAfter(frame)
		frame.InsertAfter(tail)
		write(node, before)
		dialect{d}.Write(tail, after)
		return nil
	})
}
