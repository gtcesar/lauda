package lauda_test

// The index files of a package, which list its links and its files, are kept in
// memory while it is edited: adding content must not read them again each time.

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"io"
	"runtime"
	"strings"
	"testing"

	"github.com/gtcesar/lauda"
)

// allocated returns how many megabytes work allocates.
func allocated(work func()) float64 {
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	work()
	runtime.ReadMemStats(&after)
	return float64(after.TotalAlloc-before.TotalAlloc) / 1e6
}

// distinct returns small pictures, no two alike.
func distinct(t *testing.T, count int) [][]byte {
	pictures := make([][]byte, count)
	for i := range pictures {
		img := image.NewRGBA(image.Rect(0, 0, 4, 4))
		img.Set(0, 0, color.RGBA{byte(i), byte(i >> 8), 1, 255})
		pictures[i] = pngBytes(t, img)
	}
	return pictures
}

// The limits are several times what is used: they catch a cost that grows with
// the square of the content, which here would pass a gigabyte.
func TestCostOfManyLinksAndImages(t *testing.T) {
	const count = 1000
	pictures := distinct(t, count)
	formats(t, func(t *testing.T, doc lauda.Editor, _ func() lauda.Editor) {
		body := bodyOf(t, doc)
		links := allocated(func() {
			for i := range count {
				body.AddParagraph().AddLink(fmt.Sprintf("https://example.com/%d", i), "x")
			}
		})
		images := allocated(func() {
			for _, picture := range pictures {
				body.AddImage(picture)
			}
		})
		if err := doc.Save(io.Discard); err != nil {
			t.Fatal(err)
		}
		if links > 80 || images > 250 {
			t.Errorf("links: %.0f MB, images: %.0f MB", links, images)
		}
	})
}

// What is read between two additions is up to date, and so is what is saved.
func TestIndexesReadWhileEditing(t *testing.T) {
	pictures := distinct(t, 2)
	formats(t, func(t *testing.T, doc lauda.Editor, _ func() lauda.Editor) {
		index := "word/_rels/document.xml.rels"
		if doc.Format() == lauda.ODT {
			index = "META-INF/manifest.xml"
		}
		body := bodyOf(t, doc)
		for i, picture := range pictures {
			body.AddImage(picture)
			body.AddParagraph().
				AddLink(fmt.Sprintf("https://example.com/%d", i), "x").
				AddLink(fmt.Sprintf("https://example.com/%d", i), "again")
			if got := strings.Count(part(t, doc, index), "image"+fmt.Sprint(i+1)+".png"); got != 1 {
				t.Fatal("picture", i, part(t, doc, index))
			}
		}
		var b bytes.Buffer
		if err := doc.Save(&b); err != nil {
			t.Fatal(err)
		}
		again := saveOpen(t, doc)
		got := part(t, again, index)
		if strings.Count(got, ".png") != 2 {
			t.Error(got)
		}
		if doc.Format() == lauda.DOCX &&
			(strings.Count(got, `Target="https://example.com/0"`) != 1 || strings.Count(got, `Target="https://example.com/1"`) != 1) {
			t.Error(got)
		}
		// A file added after opening again does not replace the others.
		bodyOf(t, again).AddImage(distinct(t, 3)[2])
		if got := part(t, again, index); strings.Count(got, ".png") != 3 || !strings.Contains(got, "image3.png") {
			t.Error(got)
		}
	})
}
