<div align="center">

# 📄 Lauda

**Word (`.docx`) and OpenDocument (`.odt`) documents in pure Go.**

![Go](https://img.shields.io/badge/Go-1.24+-00ADD8?logo=go&logoColor=white)
![License](https://img.shields.io/badge/license-MIT-green)
![Status](https://img.shields.io/badge/status-early%20development-orange)
![Dependencies](https://img.shields.io/badge/dependencies-none-blue)

</div>

---

*Lauda* is Portuguese for a page of text. 

## ✨ Why

- **Two formats, one contract.** `.docx` and `.odt` satisfy the same Go interface.
- **Nothing gets lost.** What the library does not understand is written back as it was.
  Parts you did not touch are copied byte for byte.
- **Standard library only.** No CGO, no LibreOffice, no Word needed to run.
- **Safe by default.** Limits against oversized files, zip bombs and path tricks.

## 🚀 Quick start

Write marks such as `${customer}` in a document made with Word or LibreOffice, then:

```go
package main

import (
	"log"

	"github.com/gtcesar/lauda/docx" // .../odt works the same way
)

func main() {
	doc, err := docx.Open("template.docx")
	if err != nil {
		log.Fatal(err)
	}
	_, err = doc.SetValues(map[string]string{
		"customer": "Acme Ltd.",
		"notes":    "First line\nSecond line",
	})
	if err != nil {
		log.Fatal(err)
	}
	if err := doc.SaveFile("proposal.docx"); err != nil {
		log.Fatal(err)
	}
}
```

Try it with the included templates:

```bash
go run ./examples/fill testdata/template.docx
go run ./examples/fill testdata/template.docx examples/output.docx cliente="Acme Ltd."
```

## 🔤 Template marks

| Method | What it does |
|---|---|
| `Text()` | text of the document, one paragraph per line |
| `Variables()` | names of the marks found |
| `SetValue(name, value)` | fills every `${name}` |
| `SetValues(map)` | fills several marks in one pass |

- Marks split into several runs by the editor are found.
- Body, headers, footers, tables, text boxes, notes and comments are covered.
- Values are escaped; line breaks and tabs become real ones.
- A value that looks like a mark is not filled again.

## 🧱 Creating content

Everything from here on works the same in both formats. `lauda.Editor` is the interface
both satisfy, so one function can write a `.docx` or an `.odt`:

```go
func report(doc lauda.Editor) error { /* ... */ }

word, _ := docx.New()
open, _ := odt.New()
```

```go
doc, err := docx.New() // or docx.Open an existing file
if err != nil {
	return err
}
body, err := doc.Body()
if err != nil {
	return err
}

body.AddParagraph(lauda.ParagraphStyle{Align: lauda.AlignCenter}).
	AddText("Inspection report", lauda.TextStyle{Bold: true, Size: 18})

table := body.AddTable(lauda.TableStyle{Width: lauda.Cm(17), Borders: true})
row := table.AddRow(lauda.RowStyle{Header: true})
row.AddCell(lauda.Cm(12)).AddText("Item")
row.AddCell(lauda.Cm(5)).AddText("Result")

return doc.SaveFile("report.docx")
```

A mark that sits alone in its paragraph can be replaced by any content:

```go
doc.SetBlock("items", func(c lauda.Container) {
	c.AddTable(lauda.TableStyle{Borders: true}).AddRow().AddCell(lauda.Cm(8)).AddText("Hoist")
})
```

Cells can span columns and rows (`CellStyle{ColSpan: 2}`, `CellStyle{RowSpan: 3}`); the
covered cells are filled in for you. Full example: `go run ./examples/report examples/output.docx` (or `output.odt`).

## 🖼️ Images

PNG, JPEG and GIF, given as bytes, so they can come from disk, a database or a request.

```go
// Replace a mark with an image, keeping the text around it.
doc.SetImage("signature", signature, lauda.ImageStyle{Width: lauda.Px(160), Height: lauda.Px(60)})

// Add an image to the body, a cell or a paragraph.
body.AddImage(photo, lauda.ImageStyle{Width: lauda.Cm(8)})
```

| Size given | Result |
|---|---|
| none | pixel size at 96 dpi, reduced to the page text width if wider |
| `Width` or `Height` | the other side follows the proportion |
| both | fitted inside that box, without distortion |
| both and `Stretch` | exactly that size |

A photo gallery is a table without borders built with `SetBlock`. Images are stored as
given: the library does not resize pixels or apply the EXIF orientation of a camera, so
prepare large photos first. An image repeated many times is stored only once.

## 📄 Pages, headers and footers

```go
page, err := doc.Section() // the last section, usually the only one
if err != nil {
	return err
}
page.SetPage(lauda.PageStyle{
	Size:    lauda.A4,
	Margins: &lauda.Margins{Top: lauda.Cm(2.5), Right: lauda.Cm(2), Bottom: lauda.Cm(2), Left: lauda.Cm(3)},
})

footer, err := page.Footer()
if err != nil {
	return err
}
footer.AddParagraph(lauda.ParagraphStyle{Align: lauda.AlignCenter}).
	AddText("Page ").AddPageNumber().AddText(" of ").AddPageCount()

// A new page with its own setup.
doc.AddSection(lauda.PageStyle{Orientation: lauda.Landscape})
```

- A header or footer is an ordinary container: text, tables and images work in it.
- If the template already has one, new content goes at its end.
- A new section shows the headers of the previous one until it asks for its own. The same
  header may be shared by several sections, so changing it changes all of them.
- `Header(lauda.FirstPage)` and `Header(lauda.EvenPages)` turn on a different first page or
  even pages. Those pages then show **only** what you put in them, for the header **and**
  the footer, so repeat the page number there if you want it.
- `doc.Sections()` lists all the sections of an existing document.

## 🎨 Styles and lists

```go
doc.SetDefaultText(lauda.TextStyle{Font: "Arial", Size: 11})
doc.DefineStyle(lauda.NamedStyle{
	Name:      "Note",
	Paragraph: lauda.ParagraphStyle{IndentLeft: lauda.Cm(0.5)},
	Text:      lauda.TextStyle{Italic: true, Color: "757575"},
})

body.AddHeading(1, "Findings")
body.AddParagraph(lauda.ParagraphStyle{Style: "Note"}).AddText("Dates count from issue.")

steps := body.AddList(lauda.ListStyle{Kind: lauda.Numbers})
steps.AddItem().AddText("Replace the swivel eye.")
steps.AddItem(1).AddText("Use the same manufacturer.")
```

- A style of the document is found by its name or id. `doc.Styles()` lists them; using one
  that does not exist is an error when saving.
- `DefineStyle` with the name of an existing style replaces its whole definition.
- `AddHeading` uses the heading style of the document, or creates it.
- `SetDefaultText` is the base of the document: styles that set a font or size still win.
- Each `AddList` counts on its own; levels go from 0 to 8.
- Formatting given directly (`Bold: true`) can turn something on, not off a style.

## 🔗 Links, notes and table of contents

```go
body.AddTOC(lauda.TOCStyle{Title: "Contents", MaxLevel: 2})

body.AddHeading(1, "Findings").AddBookmark("findings")
body.AddParagraph().
	AddText("See ").
	AddLink("https://example.com", "the manual").
	AddText(" or go back to ").
	AddLink("#findings", "the findings")

p := body.AddText("Load measured")
p.AddFootnote().AddText("Fictitious test.")
p.AddEndnote().AddText("Shown at the end of the document.")
```

- The table of contents lists the headings of the body and is written when the document
  is saved, so it may come before them. Each entry is a link.
- Page numbers of the entries: LibreOffice shows them in `.odt`. In `.docx` they stay
  empty until the editor updates the table (in Word, select it and press F9).
- Bookmark names start with a letter and have letters, digits and `_`, up to 40.
- `AddFootnote` and `AddEndnote` return the paragraph of the note. Notes are accepted
  only in the body, not in headers, footers or other notes.

## 📝 Reviewing and forms

```go
body.AddText("Rejected").AddComment("Ana").AddText("Check the measurement.")

comments, _ := doc.Comments() // author, date and text
changes, _ := doc.Changes()   // pending tracked changes
doc.AcceptChanges()           // or doc.RejectChanges()
doc.RemoveComments()
```

- A comment covers what its paragraph holds at that point. Comments are only accepted in
  the body.
- The library reads, accepts and rejects tracked changes; it does not record new ones.
- In `.odt` the formatting of before a change is not stored, so `RejectChanges` returns
  `ErrUnsupported` if there is a change of formatting, and touches nothing.

Content controls are a Word feature, so they live in `lauda/docx`:

```go
doc, _ := docx.Open("form.docx")
controls, _ := doc.Controls()            // tag, title, type and value
doc.SetControl("client", "Acme Ltda.")  // by tag or title
```

Text, rich text, date and list controls can be filled. Check boxes, pictures, controls
holding tables and controls bound to data return `ErrUnsupported`.

## ↔️ Where the formats differ

The code is the same; a few results are not, because the formats work differently.

| Subject | `.docx` | `.odt` |
|---|---|---|
| Header of a new section | shared with the previous one until it gets its own | copied; later changes do not follow |
| First and even pages | show only what you put in them | set both header and footer to be sure of the result |
| `FirstNumber` in the first section | any time | after the section has a paragraph or table |
| Page numbers in a table of contents | empty until the editor updates it | shown by LibreOffice |
| Rejecting a change of formatting | supported | `ErrUnsupported` |
| Content controls | `Controls`, `SetControl` | — |
| `SetBlock` for a mark inside a list item | supported | `ErrUnsupported` |
| Strict variant of the format | creation not supported | — |

## 📦 Packages

| Package | What it does |
|---|---|
| `lauda` | common interface, options and errors |
| `lauda/docx` | Word documents |
| `lauda/odt` | OpenDocument text |

## 🗺️ Roadmap

| Version | Delivery | |
|---|---|---|
| 0.1 | open and save without changing content | ✅ |
| 0.2 | read text, template marks and values | ✅ |
| 0.3 | paragraphs, formatting and tables | ✅ |
| 0.4 | images | ✅ |
| 0.5 | pages, headers, footers, page numbers | ✅ |
| 0.6 | named styles and lists | ✅ |
| 0.7 | `.odt` parity for document creation | ✅ |
| 0.8 | links, bookmarks, notes, table of contents | ✅ |
| 0.9 | comments, tracked changes, content controls | ✅ |
| 1.0 | stable API | |

## 🧪 Development

```bash
go test ./...
```

Documents saved by the tests have been opened with LibreOffice. Microsoft Word has not
been verified yet.

## 📜 License

[MIT](LICENSE) © Augusto César da Costa Marques
