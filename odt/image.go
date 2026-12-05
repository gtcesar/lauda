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

type extent struct{ width, height lauda.Length }

func (d *Document) picture(data []byte, style lauda.ImageStyle) (document.Picture, extent, error) {
	picture, err := document.ReadPicture(data)
	if err != nil {
		return picture, extent{}, err
	}
	width, height, err := picture.Size(style, d.textWidth())
	return picture, extent{width, height}, err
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
	return frame, nil
}

// AddImage appends an image to the line. A problem is reported on Save.
func (p *paragraph) AddImage(data []byte, style ...lauda.ImageStyle) lauda.Paragraph {
	p.doc.core.Writing(p.node)
	picture, size, err := p.doc.picture(data, document.First(style))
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
	picture, size, err := d.picture(data, document.First(style))
	if err != nil {
		return 0, err
	}
	if _, err := d.builder(contentName); err != nil {
		return 0, err
	}
	return d.core.ReplaceMarks(scope, name, func(part string, node *xmltree.Node, before, after string) error {
		b, err := d.builder(part)
		if err != nil {
			return err
		}
		frame, err := b.frame(picture, size)
		if err != nil {
			return err
		}
		head, tail := xmltree.NewText(""), xmltree.NewText("")
		for _, next := range []*xmltree.Node{head, frame, tail} {
			node.InsertBefore(next)
		}
		node.Remove()
		dialect{d}.Write(head, before)
		dialect{d}.Write(tail, after)
		return nil
	})
}
