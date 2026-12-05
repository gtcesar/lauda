package document

// Images: what both formats need to know about a picture before storing it.

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"math"

	// A blank import registers a decoder: image.DecodeConfig can then read the
	// header of that format.
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	"github.com/gtcesar/lauda"
)

// Picture is an image ready to be stored in a package.
type Picture struct {
	Data        []byte
	Extension   string // "png", "jpeg" or "gif"
	ContentType string
	Width       int // in pixels
	Height      int
}

// ReadPicture checks the data. The header is read and the structure is followed
// to the end, to refuse a truncated file. The pixels are never decoded, and the
// image is stored exactly as given.
func ReadPicture(data []byte) (Picture, error) {
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width <= 0 || config.Height <= 0 || !complete(format, data) {
		return Picture{}, lauda.ErrInvalidImage
	}
	return Picture{
		Data: data, Extension: format, ContentType: "image/" + format,
		Width: config.Width, Height: config.Height,
	}, nil
}

// complete reports whether a PNG, JPEG or GIF reaches its end. Whatever comes
// after the end, as some cameras write, does not matter.
func complete(format string, data []byte) bool {
	switch format {
	case "png":
		return completePNG(data)
	case "jpeg":
		return completeJPEG(data)
	case "gif":
		return completeGIF(data)
	}
	return false // another format registered by the application
}

// A PNG is a signature and a series of chunks, the last one named IEND.
func completePNG(data []byte) bool {
	for at := 8; at+12 <= len(data); {
		size := int(binary.BigEndian.Uint32(data[at:]))
		if size < 0 || size > len(data)-at-12 {
			return false
		}
		if string(data[at+4:at+8]) == "IEND" {
			return true
		}
		at += 12 + size
	}
	return false
}

// A JPEG has segments with their size up to the start of the scan, and the
// marker FF D9 after it. Segments are skipped because a thumbnail inside one
// has an end of its own.
func completeJPEG(data []byte) bool {
	for at := 2; at+4 <= len(data); {
		if data[at] != 0xFF {
			return false
		}
		switch marker := data[at+1]; {
		case marker == 0xFF: // padding
			at++
		case marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7): // no size
			at += 2
		case marker == 0xDA:
			return bytes.Contains(data[at+2:], []byte{0xFF, 0xD9})
		default:
			at += 2 + int(binary.BigEndian.Uint16(data[at+2:]))
		}
	}
	return false
}

// A GIF is a header, an optional colour table and blocks up to the trailer.
func completeGIF(data []byte) bool {
	// table returns the size of the colour table announced by a flags byte.
	table := func(flags byte) int {
		if flags&0x80 == 0 {
			return 0
		}
		return 3 << (flags&7 + 1)
	}
	if len(data) < 13 {
		return false
	}
	at, images := 13+table(data[10]), 0
	// blocks skips a series of sized blocks ended by an empty one.
	blocks := func() bool {
		for at < len(data) {
			size := int(data[at])
			at += 1 + size
			if size == 0 {
				return true
			}
		}
		return false
	}
	for at < len(data) {
		switch data[at] {
		case 0x3B: // trailer
			return images > 0
		case 0x21: // extension: introducer and label
			at += 2
		case 0x2C: // image: descriptor, colour table and code size
			if at+10 > len(data) {
				return false
			}
			at += 10 + table(data[at+9]) + 1
			images++
		default:
			return false
		}
		if !blocks() {
			return false
		}
	}
	return images > 0 && at == len(data) // some writers leave the trailer out
}

// Size applies the rules of lauda.ImageStyle. limit is the widest an image
// without a requested size may be.
func (p Picture) Size(style lauda.ImageStyle, limit lauda.Length) (width, height lauda.Length, err error) {
	if style.Width < 0 || style.Height < 0 {
		return 0, 0, fmt.Errorf("%w: negative image size", lauda.ErrInvalidStyle)
	}
	if err := checkPlacement(style); err != nil {
		return 0, 0, err
	}
	if style.Stretch && (style.Width == 0 || style.Height == 0) {
		return 0, 0, fmt.Errorf("%w: Stretch needs width and height", lauda.ErrInvalidStyle)
	}
	if style.Stretch {
		return style.Width, style.Height, nil
	}

	w, h := float64(lauda.Px(float64(p.Width))), float64(lauda.Px(float64(p.Height)))
	var scale float64
	switch {
	case style.Width > 0 && style.Height > 0:
		scale = min(float64(style.Width)/w, float64(style.Height)/h)
	case style.Width > 0:
		scale = float64(style.Width) / w
	case style.Height > 0:
		scale = float64(style.Height) / h
	default:
		scale = min(1, float64(limit)/w)
	}
	// A side is never zero, or the editor would reject the drawing.
	side := func(v float64) lauda.Length { return lauda.Length(max(1, math.Round(v*scale))) }
	return side(w), side(h), nil
}

// checkPlacement refuses a place for an image that cannot be written.
func checkPlacement(style lauda.ImageStyle) error {
	refuse := func(why string) error { return fmt.Errorf("%w: %s", lauda.ErrInvalidStyle, why) }
	switch {
	case style.Wrap < lauda.WrapInline || style.Wrap > lauda.WrapFront:
		return refuse("image wrapping")
	case style.Align < lauda.AlignDefault || style.Align > lauda.AlignRight:
		return refuse("an image is aligned left, center or right")
	case style.VAlign < lauda.VAlignDefault || style.VAlign > lauda.VAlignBottom:
		return refuse("vertical alignment of an image")
	case max(style.X, -style.X) > math.MaxInt32 || max(style.Y, -style.Y) > math.MaxInt32:
		return refuse("image placed more than 59 metres away")
	case style.Wrap == lauda.WrapInline && (style.X != 0 || style.Y != 0 || style.FromPage ||
		style.Align != lauda.AlignDefault || style.VAlign != lauda.VAlignDefault):
		return refuse("only a floating image has a place of its own")
	case style.Align != lauda.AlignDefault && style.X != 0:
		return refuse("an image has X or Align, not both")
	case style.VAlign != lauda.VAlignDefault && (style.Y != 0 || !style.FromPage):
		return refuse("VAlign of an image goes with FromPage and without Y")
	}
	return nil
}
