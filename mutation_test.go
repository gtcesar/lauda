package lauda_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/docx"
	"github.com/gtcesar/lauda/internal/xmltree"
	"github.com/gtcesar/lauda/odt"
)

// This file checks that documents nobody would write by hand are still handled:
// the content of the test files is cut, repeated and moved around, element by
// element, and the result goes through what a program does with a document.

// repack returns the package with the content of one part replaced.
func repack(t testing.TB, original []byte, part string, content []byte) []byte {
	t.Helper()
	r, err := zip.NewReader(bytes.NewReader(original), int64(len(original)))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	for _, f := range r.File {
		dst, err := w.CreateHeader(&zip.FileHeader{Name: f.Name, Method: f.Method})
		if err != nil {
			t.Fatal(err)
		}
		if f.Name == part {
			dst.Write(content)
			continue
		}
		src, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		io.Copy(dst, src)
		src.Close()
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

var xmlToken = regexp.MustCompile(`<[^>]*>|[^<]+`)

// mutate changes the structure of an XML text and keeps it well formed: every
// step works on whole elements.
func mutate(rng *rand.Rand, source string) string {
	tokens := xmlToken.FindAllString(source, -1)
	for steps := rng.Intn(4) + 1; steps > 0; steps-- {
		// The end of each element, by the position of its start.
		ends := map[int]int{}
		var open, starts []int
		for i, token := range tokens {
			switch {
			case !strings.HasPrefix(token, "<") || strings.HasPrefix(token, "<?") || strings.HasPrefix(token, "<!"):
			case strings.HasPrefix(token, "</"):
				if len(open) > 0 {
					ends[open[len(open)-1]] = i
					open = open[:len(open)-1]
				}
			case strings.HasSuffix(token, "/>"):
				ends[i] = i
				starts = append(starts, i)
			default:
				open = append(open, i)
				starts = append(starts, i)
			}
		}
		if len(starts) < 3 {
			break
		}
		// Never the root: the document would have none, or two.
		from := starts[1+rng.Intn(len(starts)-1)]
		to := ends[from]
		piece := append([]string(nil), tokens[from:to+1]...)
		without := func() []string { return append(append([]string(nil), tokens[:from]...), tokens[to+1:]...) }
		// Somewhere inside the root, between two tokens.
		inside := func(list []string) int { return 2 + rng.Intn(max(len(list)-3, 1)) }
		insert := func(list []string, at int, piece []string) []string {
			at = min(at, len(list))
			return append(append(append([]string(nil), list[:at]...), piece...), list[at:]...)
		}
		switch rng.Intn(7) {
		case 0: // remove an element
			tokens = without()
		case 1: // repeat it where it is
			tokens = insert(tokens, to+1, piece)
		case 2: // move it somewhere else
			rest := without()
			tokens = insert(rest, inside(rest), piece)
		case 3: // copy it somewhere else
			tokens = insert(tokens, inside(tokens), piece)
		case 4: // keep its content without it
			if to > from {
				tokens = append(append(append([]string(nil), tokens[:from]...), tokens[from+1:to]...), tokens[to+1:]...)
			}
		case 5: // a mark in the middle of some text, or split between two elements
			if at := inside(tokens); !strings.HasPrefix(tokens[at], "<") {
				text := tokens[at]
				cut := rng.Intn(len(text) + 1)
				for cut > 0 && cut < len(text) && (text[cut]&0xC0 == 0x80 || strings.LastIndex(text[:cut], "&") > strings.LastIndex(text[:cut], ";")) {
					cut--
				}
				tokens[at] = text[:cut] + []string{"${customer}", "${", "}", "${/items}", "${items}"}[rng.Intn(5)] + text[cut:]
			}
		case 6: // empty it
			if to > from {
				tokens = append(append([]string(nil), tokens[:from+1]...), tokens[to:]...)
			}
		}
	}
	return strings.Join(tokens, "")
}

// exercise calls what a program does with a document somebody else sent, each
// kind of work on a copy of its own, so that what one of them cannot do does not
// keep the others from being saved. No answer is checked: the content is
// whatever the mutation left, so an error is fine. A panic is not, nor a saved
// file that cannot be opened again.
func exercise(data []byte, open func([]byte) (lauda.Editor, error), picture []byte) error {
	for name, work := range map[string]func(lauda.Editor){
		"read":    func(doc lauda.Editor) { tryRead(doc) },
		"fill":    func(doc lauda.Editor) { tryFill(doc, picture) },
		"review":  func(doc lauda.Editor) { doc.AcceptChanges(); doc.RemoveComments() },
		"reject":  func(doc lauda.Editor) { doc.RejectChanges() },
		"change":  tryChange,
		"rows":    tryRows,
		"add":     func(doc lauda.Editor) { tryAdd(doc, picture) },
		"layout":  func(doc lauda.Editor) { tryLayout(doc, picture) },
		"nothing": func(lauda.Editor) {},
	} {
		doc, err := open(data)
		if err != nil {
			return nil
		}
		if _, err := doc.Text(); err != nil {
			return nil // not a document: there is nothing to keep
		}
		before := map[string][]byte{}
		for _, part := range doc.Parts() {
			before[part], _ = doc.Part(part)
		}
		work(doc)
		if err := saves(doc, open, before); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	return nil
}

// saves checks that a document that is saved without error opens again, with
// every part the library wrote still being XML.
func saves(doc lauda.Editor, open func([]byte) (lauda.Editor, error), before map[string][]byte) error {
	var saved bytes.Buffer
	if err := doc.Save(&saved); err != nil {
		return nil
	}
	// A part the library did not write is not its fault.
	changed := map[string]bool{}
	for _, name := range doc.Parts() {
		after, _ := doc.Part(name)
		changed[name] = !bytes.Equal(after, before[name])
	}
	again, err := open(saved.Bytes())
	if err != nil {
		return fmt.Errorf("saved without error, but does not open again: %w", err)
	}
	if _, err := again.Text(); err != nil {
		return fmt.Errorf("saved without error, but the text cannot be read again: %w", err)
	}
	for _, name := range again.Parts() {
		if !isXML(name) {
			continue
		}
		data, err := again.Part(name)
		if err != nil {
			return fmt.Errorf("saved without error, but %s cannot be read: %w", name, err)
		}
		if _, err := xmltree.Parse(data); err != nil && changed[name] {
			return fmt.Errorf("saved without error, but %s is not XML: %w", name, err)
		}
	}
	return nil
}

func tryRead(doc lauda.Editor) {
	doc.Variables()
	doc.Comments()
	doc.Changes()
	doc.Properties()
	doc.Styles()
	doc.Sections()
	if body, err := doc.Body(); err == nil {
		visitBlocks(body, 0)
	}
}

// tryFill does with each mark one of the things a template is filled with.
func tryFill(doc lauda.Editor, picture []byte) {
	names, _ := doc.Variables()
	values := map[string]string{}
	for i, name := range names {
		switch i % 5 {
		case 0:
			doc.RepeatRow(name, 2, func(i int, item lauda.Fragment) error {
				_, err := item.SetValue(name, "row\n<&>")
				return err
			})
		case 1:
			doc.RepeatBlock(name, 2, nil)
		case 2:
			doc.SetInline(name, func(p lauda.Paragraph) {
				p.AddText("bold", lauda.TextStyle{Bold: true}).AddLink("https://example.com", "link")
			})
		case 3:
			doc.SetBlock(name, func(c lauda.Container) {
				c.AddTable().AddRow().AddCell(lauda.Cm(3)).AddText("cell")
			})
		case 4:
			doc.SetImage(name, picture, lauda.ImageStyle{Wrap: lauda.ImageWrap(i % 5)})
		}
		values[name] = "value ${" + name + "}\t\x00\nline"
	}
	doc.SetValues(values)
}

// tryChange edits and removes what is in the body.
func tryChange(doc lauda.Editor) {
	body, err := doc.Body()
	if err != nil {
		return
	}
	for i, block := range body.Blocks() {
		if p, ok := block.(lauda.Paragraph); ok && i%3 == 0 {
			p.SetText("changed")
			p.Replace("a", "b")
		}
		if i%5 == 4 {
			if before, err := block.Before(); err == nil {
				before.AddText("before")
			}
		}
		if i%5 == 2 {
			if after, err := block.After(); err == nil {
				after.AddList().AddItem().AddText("after")
			}
		}
		if i%7 == 6 {
			block.Remove()
		}
	}
}

// tryRows adds rows to the tables of the body and removes some.
func tryRows(doc lauda.Editor) {
	body, err := doc.Body()
	if err != nil {
		return
	}
	for _, block := range body.Blocks() {
		table, ok := block.(lauda.Table)
		if !ok {
			continue
		}
		for _, cell := range table.AddRow(lauda.RowStyle{Height: lauda.Cm(1)}).Cells() {
			cell.AddText("more")
		}
		table.AddRow()
		if rows := table.Rows(); len(rows) > 2 {
			rows[0].Remove()
			rows[len(rows)-2].Remove()
		}
		for _, row := range table.Rows() {
			for _, cell := range row.Cells() {
				cell.AddText("in every cell")
			}
		}
	}
}

// tryAdd writes one of each kind of content at the end of the body.
func tryAdd(doc lauda.Editor, picture []byte) {
	body, err := doc.Body()
	if err != nil {
		return
	}
	style := ""
	if doc.DefineStyle(lauda.NamedStyle{Name: "Mutation", Text: lauda.TextStyle{Bold: true, Language: "pt-BR"}}) == nil {
		style = "Mutation"
	}
	body.AddText("added").AddFootnote().AddText("note")
	body.AddHeading(2, "Heading").AddBookmark("mark")
	body.AddTOC(lauda.TOCStyle{Title: "Contents"})
	list := body.AddList(lauda.ListStyle{Kind: lauda.Numbers})
	list.AddItem().AddText("one", lauda.TextStyle{Italic: true})
	list.AddItem(1).AddLink("#mark", "two").AddEndnote().AddText("end")
	body.AddParagraph(lauda.ParagraphStyle{Style: style, KeepNext: true}).AddComment("fuzz").AddText("comment")
	body.AddImage(picture, lauda.ImageStyle{Width: lauda.Cm(2)})
	row := body.AddTable(lauda.TableStyle{Borders: true}).AddRow()
	row.AddCell(lauda.Cm(3), lauda.CellStyle{RowSpan: 1}).AddText("a")
	row.AddCell(lauda.Cm(3)).AddImage(picture)
	doc.SetDefaultText(lauda.TextStyle{Font: "Arial", Size: 10})
	doc.SetProperties(lauda.Properties{Title: "Mutated", Keywords: "a, b"})
}

// tryLayout changes the pages and what goes around them.
func tryLayout(doc lauda.Editor, picture []byte) {
	if section, err := doc.Section(); err == nil {
		section.SetPage(lauda.PageStyle{Columns: 2})
		if header, err := section.Header(); err == nil {
			header.AddText("header").AddPageNumber()
			header.AddImage(picture, lauda.ImageStyle{Wrap: lauda.WrapBehind})
		}
		if footer, err := section.Footer(lauda.FirstPage); err == nil {
			footer.AddParagraph().AddPageCount()
		}
	}
	if section, err := doc.AddSection(lauda.PageStyle{Orientation: lauda.Landscape}); err == nil {
		if header, err := section.Header(); err == nil {
			header.AddText("second header")
		}
	}
	if body, err := doc.Body(); err == nil {
		body.AddText("after the new section")
	}
}

func visitBlocks(c lauda.Container, depth int) {
	if depth > 50 {
		return
	}
	for _, block := range c.Blocks() {
		switch b := block.(type) {
		case lauda.Paragraph:
			b.Text()
			b.Style()
			b.HeadingLevel()
		case lauda.Table:
			for _, row := range b.Rows() {
				for _, cell := range row.Cells() {
					visitBlocks(cell, depth+1)
				}
			}
		}
	}
}

// TestMutatedDocuments runs a fixed set of mutations, the same on every run.
// LAUDA_MUTATIONS=20000 tries more of them, LAUDA_MUTATION_SEED another set and
// LAUDA_CORPUS the documents of a folder besides the test files;
// a document that fails is written to the folder of LAUDA_MUTATION_OUT.
func TestMutatedDocuments(t *testing.T) {
	rounds := 40
	if n, err := strconv.Atoi(os.Getenv("LAUDA_MUTATIONS")); err == nil {
		rounds = n
	}
	seed, _ := strconv.ParseInt(os.Getenv("LAUDA_MUTATION_SEED"), 10, 64)
	picture := pngOf(t, 8, 8)
	formats := []struct {
		extension string
		open      func([]byte) (lauda.Editor, error)
	}{
		{".docx", func(data []byte) (lauda.Editor, error) { return docx.OpenBytes(data) }},
		{".odt", func(data []byte) (lauda.Editor, error) { return odt.OpenBytes(data) }},
	}
	for _, format := range formats {
		files, err := filepath.Glob("testdata/*" + format.extension)
		if err != nil || len(files) == 0 {
			t.Fatalf("no test files: %v", err)
		}
		// Documents of your own are mutated too.
		if root := os.Getenv("LAUDA_CORPUS"); root != "" {
			filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
				if err == nil && !d.IsDir() && filepath.Ext(path) == format.extension {
					files = append(files, path)
				}
				return nil
			})
		}
		for _, path := range files {
			original, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := format.open(original); err != nil {
				continue // not a document of this format, whatever its name
			}
			parts := contents(t, original)
			var names []string
			for name := range parts {
				if isXML(name) {
					names = append(names, name)
				}
			}
			slices.Sort(names)
			rng := rand.New(rand.NewSource(seed))
			failures := 0
			for round := 0; round < rounds && failures < 3; round++ {
				// The main content more often than the rest.
				part := names[rng.Intn(len(names))]
				if main := map[string]string{".docx": "word/document.xml", ".odt": "content.xml"}[format.extension]; round%2 == 0 {
					part = main
				}
				mutated := mutate(rng, parts[part])
				data := repack(t, original, part, []byte(mutated))
				if _, err := format.open(data); err != nil {
					continue
				}
				started := time.Now()
				problem := func() (problem error) {
					defer func() {
						if r := recover(); r != nil {
							problem = fmt.Errorf("panic: %v\n%s", r, debug.Stack())
						}
					}()
					return exercise(data, format.open, picture)
				}()
				if problem == nil && time.Since(started) > 5*time.Second {
					problem = fmt.Errorf("took %v", time.Since(started))
				}
				if problem != nil {
					failures++
					t.Errorf("%s, %s, seed %d, round %d: %v", path, part, seed, round, problem)
					if dir := os.Getenv("LAUDA_MUTATION_OUT"); dir != "" {
						name := fmt.Sprintf("%s-%d-%d-%s", filepath.Base(path), seed, round, filepath.Base(part))
						os.WriteFile(filepath.Join(dir, name), []byte(mutated), 0o644)
					}
				}
			}
		}
	}
}

// A row straight inside a cell, with no table of its own, is not in the list of
// rows of the table around it.
func TestRepeatRowOutOfPlace(t *testing.T) {
	formats(t, func(t *testing.T, doc lauda.Editor, reopen func() lauda.Editor) {
		table := template(t, doc).AddTable()
		table.AddRow().AddCell(lauda.Cm(4)).AddText("${item}")
		part, cell, row := "word/document.xml", regexp.MustCompile(`<w:tc>`), "w:tr"
		if doc.Format() == lauda.ODT {
			part, cell, row = "content.xml", regexp.MustCompile(`<table:table-cell[^>]*>`), "table:table-row"
		}
		var saved bytes.Buffer
		if err := doc.Save(&saved); err != nil {
			t.Fatal(err)
		}
		content := contents(t, saved.Bytes())[part]
		opening := cell.FindString(content)
		closing := "</" + opening[1:strings.IndexAny(opening, " >")] + ">"
		if opening == "" || strings.Count(content, closing) != 1 {
			t.Fatalf("one cell expected in %s", content)
		}
		content = strings.Replace(content, opening, opening+"<"+row+">"+opening, 1)
		content = strings.Replace(content, closing, closing+"</"+row+">"+closing, 1)

		var odd lauda.Editor
		var err error
		if data := repack(t, saved.Bytes(), part, []byte(content)); doc.Format() == lauda.ODT {
			odd, err = odt.OpenBytes(data)
		} else {
			odd, err = docx.OpenBytes(data)
		}
		if err != nil {
			t.Fatal(err)
		}
		count, err := odd.RepeatRow("item", 2, nil)
		if count != 0 || !errors.Is(err, lauda.ErrUnsupported) {
			t.Errorf("RepeatRow = %d, %v; want ErrUnsupported", count, err)
		}
		if text, err := odd.Text(); err != nil || text != "${item}" {
			t.Errorf("text = %q, %v; want it as it was", text, err)
		}
	})
}
