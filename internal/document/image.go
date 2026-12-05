package document

// Images: what both formats need to know about a picture before storing it.

import (
	"bytes"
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

// ReadPicture checks the data. Only the header is read: the pixels are never
// decoded, and the image is stored exactly as given.
func ReadPicture(data []byte) (Picture, error) {
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width <= 0 || config.Height <= 0 {
		return Picture{}, lauda.ErrInvalidImage
	}
	return Picture{
		Data: data, Extension: format, ContentType: "image/" + format,
		Width: config.Width, Height: config.Height,
	}, nil
}

// Size applies the rules of lauda.ImageStyle. limit is the widest an image
// without a requested size may be.
func (p Picture) Size(style lauda.ImageStyle, limit lauda.Length) (width, height lauda.Length, err error) {
	if style.Width < 0 || style.Height < 0 {
		return 0, 0, fmt.Errorf("%w: negative image size", lauda.ErrInvalidStyle)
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
