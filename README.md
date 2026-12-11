<div align="center">

# 📄 Lauda

**Word (`.docx`) and OpenDocument (`.odt`) documents in pure Go.**<br>
Fill templates, write reports, review documents — one API, two formats.

[![Go Reference](https://pkg.go.dev/badge/github.com/gtcesar/lauda.svg)](https://pkg.go.dev/github.com/gtcesar/lauda)
![Go](https://img.shields.io/badge/Go-1.24+-00ADD8?logo=go&logoColor=white)
![Dependencies](https://img.shields.io/badge/dependencies-none-blue)
![License](https://img.shields.io/badge/license-MIT-green)
![Status](https://img.shields.io/badge/status-1.0%20%C2%B7%20stable%20API-brightgreen)

**[📖 Documentation](https://github.com/gtcesar/lauda/wiki)** · [Changelog](CHANGELOG.md) · [Releases](https://github.com/gtcesar/lauda/releases)

<br>

<img src="docs/sample-report.png" width="520" alt="Inspection report created by Lauda: header, table of contents, table with merged cells, lists, pictures and a footnote">

<sub>Made by <a href="examples/report/main.go"><code>examples/report</code></a>, as <code>.odt</code>, and opened in LibreOffice.</sub>

</div>

---

## 📚 Contents

[Why](#-why) · [Install](#-install) · [Open and save](#-open-and-save) ·
[Fill a template](#-fill-a-template) ·
[Formatted text in a line](#%EF%B8%8F-formatted-text-in-a-line) ·
[Repeat rows and blocks](#-repeat-rows-and-blocks) ·
[Write a document](#-write-a-document) ·
[Walk through a document](#-walk-through-a-document) ·
[Change a document](#%EF%B8%8F-change-a-document) · [Images](#%EF%B8%8F-images) ·
[Pages](#-pages-headers-and-footers) · [Styles and lists](#-styles-and-lists) ·
[Links, notes, contents](#-links-notes-and-table-of-contents) ·
[Review and forms](#-review-and-forms) · [Errors](#%EF%B8%8F-errors) ·
[Formats](#%EF%B8%8F-where-the-formats-differ) · [How it works](#-how-it-works) ·
[Status](#-status) ·
[Roadmap](#%EF%B8%8F-roadmap)

## ✨ Why

| | |
|---|---|
| 🔁 **One code, two formats** | The same function writes a `.docx` or an `.odt`. |
| 🧷 **Nothing gets lost** | What the library does not understand is written back as it was. Parts you did not touch are copied byte for byte. |
| 📦 **Standard library only** | No CGO, no LibreOffice, no Word, no third-party modules. |
| 🛡️ **Careful with strangers' files** | Limits against oversized packages, zip bombs, path tricks and XML tricks. |

## 📥 Install

```bash
go get github.com/gtcesar/lauda
```

| Package | What it does |
|---|---|
| `github.com/gtcesar/lauda` | common interfaces, options, measures and errors |
| `github.com/gtcesar/lauda/docx` | Word documents |
| `github.com/gtcesar/lauda/odt` | OpenDocument text |

## 💾 Open and save

Each format has the same four ways in, and each document two ways out:

| | |
|---|---|
| `docx.New()` | an empty document |
| `docx.Open(path)` | from a file |
| `docx.OpenBytes(data)` | from memory |
| `docx.OpenReader(r, size)` | from any `io.ReaderAt`, such as an uploaded file |
| `doc.SaveFile(path)` | to a file |
| `doc.Save(w)` | to any `io.Writer`, such as an HTTP response |

The `odt` package is the same. The [wiki](https://github.com/gtcesar/lauda/wiki) documents
every method, and shows how to serve a document over HTTP.

## 🔤 Fill a template

Write marks such as `${customer}` in a document made with Word or LibreOffice. Then:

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

| Method | What it does |
|---|---|
| `Text()` | text of the document, one paragraph per line |
| `Variables()` | names of the marks found |
| `SetValue(name, value)` | fills every `${name}` |
| `SetValues(map)` | fills several marks in one pass |
| `SetInline(name, build)` | puts formatted text, links and more where the mark is |
| `SetImage(name, data)` | puts a picture where the mark is |
| `SetBlock(name, build)` | replaces a mark that is alone in its paragraph with any content |

- Marks may be written another way: `docx.Open(path, lauda.WithDelimiters("{{", "}}"))`
  reads `{{customer}}`, and blocks end with `{{/name}}`.
- Marks that the editor split into pieces are still found.
- `SetBlock` never throws content away: if the paragraph of the mark also holds a picture,
  a note, a comment, a bookmark or a typed page break, it returns `ErrUnsupported` and
  changes nothing.
  A "page break before" is kept.
- Body, headers, footers, tables, text boxes, notes and comments are covered.
- Values are escaped. A value that looks like a mark is not filled again in the same call;
  a later call does fill it, so give all values at once when they come from users.

Try it with the templates in the repository:

```bash
go run ./examples/fill testdata/template.docx
go run ./examples/fill testdata/template.docx examples/output.docx customer="Acme Ltd."
```

## ✍️ Formatted text in a line

`SetValue` keeps the formatting of the mark. To choose it, or to put more than plain text in
the middle of a sentence, such as `Result: ${verdict}, as the standard says.`, use
`SetInline`:

```go
_, err = doc.SetInline("verdict", func(p lauda.Paragraph) {
	p.AddText("Rejected", lauda.TextStyle{Bold: true, Color: "C00000"})
	p.AddText(" (see ")
	p.AddLink("#appendix", "the appendix")
	p.AddText(")")
})
```

- The text before and after the mark stays, in the same paragraph.
- What is added starts with the formatting of the mark; the `TextStyle` you give adds to it
  or replaces it. It cannot turn off, say, a bold that the mark already has.
- The `Paragraph` is the same used to write documents: text, links, pictures, page numbers,
  bookmarks, footnotes, endnotes and comments. A comment covers what was added before it.
- `build` runs once for each place, in reading order, and its `Paragraph` is valid only
  while it runs. If it adds nothing, or is `nil`, the mark is just removed.
- A link cannot go where the mark is already inside a link or, in `.docx`, inside a control
  of plain text: `ErrUnsupported`, and the content stays as it was.
- If something `build` asks for cannot be done, such as a footnote for a mark in a header or
  an invalid style, `SetInline` and `SetBlock` return that error and change nothing.
- For paragraphs and tables, use `SetBlock`.

## 🔁 Repeat rows and blocks

For lists, such as the items of an inspection or the lines of a proposal, the template has
the row only once:

| Item | Photo |
|---|---|
| `${item.name}` | `${item.photo}` |

```go
_, err = doc.RepeatRow("item.name", len(items), func(i int, row lauda.Fragment) error {
	if _, err := row.SetValue("item.name", items[i].Name); err != nil {
		return err
	}
	_, err := row.SetImage("item.photo", items[i].Photo, lauda.ImageStyle{Width: lauda.Cm(4)})
	return err
})
```

A larger part, with paragraphs and tables, goes between a paragraph `${test}` and a
paragraph `${/test}`, each mark alone in its own:

```go
doc.RepeatBlock("test", len(tests), fill) // a copy for each
doc.RepeatBlock("annex", 0, nil)          // removes it: the condition was false
doc.RepeatBlock("annex", 1, nil)          // keeps it and removes only the two marks
```

- `RepeatRow` repeats every row that holds the mark; with nested tables, the innermost one.
  Zero removes the row, and the table if no row is left.
- Rows joined by a vertical merge are one group, repeated as a whole, whichever of them
  holds the mark. This is how an item takes two or more rows, with its name in a cell that
  covers them all. The `Fragment` reaches every row of the group.
- So, if a merged cell covers a whole table with no header rows, the whole table is
  repeated.
- A `Fragment` is one copy. It has `SetValue`, `SetValues`, `SetInline`, `SetImage`,
  `SetBlock`, `RepeatRow` and `RepeatBlock`, so repetitions can be nested.
- If `fill` returns an error, the content stays as it was. A picture it had already added
  may remain unused inside the file.
- A mark that `fill` leaves empty stays in every copy. Fill the values of the whole document
  **before** repeating, so that a value of an item that looks like a mark is not filled.
- Bookmarks stay in the first copy only.
- Not supported, with `ErrUnsupported` and nothing changed: a vertical merge that joins
  header rows to others, or rows that are kept apart in the file, and content holding a
  note, a comment, a tracked change, the end of a section, or half of a field or bookmark.
- A merged cell does not grow with the copies: each copy has its own.

## 🧱 Write a document

```go
doc, err := docx.New() // or odt.New(); docx.Open adds to an existing file
if err != nil {
	return err
}
body, err := doc.Body()
if err != nil {
	return err
}

body.AddHeading(1, "Inspection report")
body.AddParagraph(lauda.ParagraphStyle{SpaceAfter: lauda.Pt(8)}).
	AddText("Customer: ").
	AddText("Acme Ltd.", lauda.TextStyle{Bold: true, Color: "1565C0"})

table := body.AddTable(lauda.TableStyle{Width: lauda.Cm(16), Borders: true})
row := table.AddRow(lauda.RowStyle{Header: true})
row.AddCell(lauda.Cm(6), lauda.CellStyle{Background: "BBDEFB"}).AddText("Item")
row.AddCell(lauda.Cm(10)).AddText("Result")

// A mark that is alone in its paragraph can become any content.
body.AddText("${remarks}")
doc.SetBlock("remarks", func(c lauda.Container) {
	c.AddText("Payment in cash.")
})

return doc.SaveFile("report.docx")
```

`lauda.Editor` is the interface both formats satisfy:

```go
func write(doc lauda.Editor) error {
	// ... works for .docx and .odt
	return doc.Err()
}
```

Only Lauda implements its interfaces, so they can gain methods in new versions. For a test
double, embed the interface in a struct and define the methods you use.

The body, a table cell, a header and the place of a mark are all a `Container`, so they
accept the same content.

A table needs at least one row, and each row a cell or a place taken by a merged cell from
above: `Save` returns `ErrInvalidStyle` until it does. Merged cells that overlap, and
negative sizes or spaces, are refused with the same error. A header row after an ordinary
one is refused with `ErrUnsupported`.

### Formatting text

`lauda.TextStyle` has the font, size and colour, bold, italic, underline, strike, and:

```go
p := body.AddText("Area: 20 m")
p.AddText("2", lauda.TextStyle{Position: lauda.Superscript}) // or lauda.Subscript
p.AddText(" overdue", lauda.TextStyle{Background: "FFFF00"}) // colour behind the text
p.AddText(" total", lauda.TextStyle{SmallCaps: true})        // or Caps
p.AddText(" late", lauda.TextStyle{UnderlineStyle: lauda.UnderlineWavy})
p.AddText(" old price", lauda.TextStyle{DoubleStrike: true})
p.AddText(" T I T L E", lauda.TextStyle{LetterSpacing: lauda.Pt(2)})
p.AddText(" internal code", lauda.TextStyle{Hidden: true})
p.AddText(" colour", lauda.TextStyle{Language: "en-GB"}) // for spelling and hyphens
```

`UnderlineStyle` also underlines, without `Underline: true`. The lines are single, double, thick, dotted, dashed, wavy and only under the words.
Hidden text is not shown nor printed, but it is in the file and `Text()` reads it: it is
not a way to keep a secret.

A style only says what it turns on: it cannot switch off what a named style already sets.

### Formatting paragraphs

`lauda.ParagraphStyle` has the alignment, the space before and after, and what follows. A
`SpaceBefore` or `SpaceAfter` of zero inherits what the style says; to leave no space, as in
the cells of a table, use `NoSpaceBefore` and `NoSpaceAfter`:

```go
body.AddParagraph(lauda.ParagraphStyle{
	IndentLeft:      lauda.Cm(1.5),
	IndentFirstLine: lauda.Cm(-1.5), // negative: a hanging indent
	LineSpacing:     1.5,            // in lines
}).AddText("1.\tFirst clause of the contract.")

// Columns made with tabs; positions are counted from the left margin of the page.
columns := lauda.ParagraphStyle{Tabs: []lauda.Tab{
	{Position: lauda.Cm(11), Align: lauda.TabRight, Leader: lauda.LeaderDots},
	{Position: lauda.Cm(15), Align: lauda.TabDecimal, Separator: ','},
}}
body.AddParagraph(columns).AddText("Inspection\t3 un\t1.250,50")

// A box around the paragraph. Each side of lauda.Borders can also be set alone.
body.AddParagraph(lauda.ParagraphStyle{
	Borders:    lauda.AllBorders(lauda.Border{Width: lauda.Pt(1), Color: "1565C0"}),
	Background: "E3F2FD",
}).AddText("Read before signing.")
```

`KeepNext`, `KeepLines`, `WidowControl` and `PageBreakBefore` say how a paragraph is
spread over pages, and `ContextualSpacing` leaves out the space between paragraphs of the
same style.

`Border{None: true}` removes a line, even one that a named style draws. Consecutive
paragraphs with the same borders are shown in a single box. The separator of a decimal tab
is only used in `.odt`; in a `.docx` it follows the language of the editor. A `.odt` may
store tab positions in relation to the indent: Lauda converts them with the indent the
paragraph has at that moment.

Word for the web shows a decimal tab as a left one. For amounts that always have the same
number of decimal places, `TabRight` looks the same everywhere.

### Formatting cells

`lauda.CellStyle` has the spans, the vertical alignment, the background, and the lines and
margins of each cell:

```go
line := lauda.Border{Width: lauda.Pt(2.25), Color: "1565C0"}
head := lauda.CellStyle{
	Borders: lauda.Borders{Bottom: line}, // only a line below, in a table without a frame
	Margins: &lauda.Margins{Top: lauda.Cm(0.2), Bottom: lauda.Cm(0.2), Left: lauda.Cm(0.2), Right: lauda.Cm(0.2)},
}
body.AddTable().AddRow().AddCell(lauda.Cm(5), head).AddText("Item")
```

A side that is not said follows the table (`TableStyle.Borders`). The line between two
cells belongs to both: to remove it from a framed table, say `Border{None: true}` on both
sides of it. Word for the web gives the margins above and below to the cell alone;
LibreOffice gives them to the whole row.

### Formatting tables and rows

`TableStyle.FixedLayout` keeps the column widths whatever is typed, and `Style` uses a
table style that a `.docx` already has, such as one of a template (`.odt` has none and
returns `ErrUnsupported`). `RowStyle{Height: lauda.Cm(1), ExactHeight: true}` keeps a row
at that height, and `CellStyle.Direction` turns the text of a cell on its side.

## 🔎 Walk through a document

`Blocks()` lists the paragraphs and tables of the body, a cell, a header or a footer, in
reading order:

```go
for _, block := range body.Blocks() {
	switch b := block.(type) {
	case lauda.Paragraph:
		if b.HeadingLevel() == 1 && b.Text() == "Conclusion" {
			// found it; b.Style() gives the name of its style
		}
	case lauda.Table:
		for _, row := range b.Rows() {
			for _, cell := range row.Cells() {
				cell.Blocks() // a cell is a Container too
			}
		}
	}
}
```

- What you get takes the same calls as new content: `AddText` on a paragraph appends to it,
  and a cell accepts anything a `Container` does.
- Content controls, sections and lists are looked into: an item of a list shows as a
  paragraph. Deleted text of tracked changes and the generated entries of a table of
  contents are left out.
- A cell merged to the right or downwards is listed once.
- Walking changes nothing in the file.

The properties of the document, what editors show about it:

```go
properties, err := doc.Properties() // title, subject, author, keywords, description, dates
err = doc.SetProperties(lauda.Properties{Title: "Inspection 042", Author: "Acme Ltd."})
```

An empty field keeps what the document has.

## ✂️ Change a document

What walking finds can also be removed, written beside and changed:

```go
for _, block := range body.Blocks() {
	p, ok := block.(lauda.Paragraph)
	if !ok {
		continue
	}
	switch p.Text() {
	case "Draft":
		err = p.Remove()
	case "Annex":
		var after lauda.Container
		if after, err = p.After(); err == nil {
			after.AddText("Added right below the title.") // any Add method works
		}
	default:
		_, err = p.Replace("Acme", "Globex") // keeps bold, colour, font...
	}
}
```

| Method | Of | What it does |
|---|---|---|
| `Remove()` | paragraph, table | takes it out |
| `Before()`, `After()` | paragraph, table | a `Container` that writes at that place, in order and in the same section |
| `Replace(old, new)` | paragraph | changes text, keeping the formatting of where each match starts |
| `SetText(text, style)` | paragraph | new content, with the formatting of the old one |
| `SetStyle(style)` | paragraph | style, alignment, spacing, indent |

- **Nothing is lost without a word.** `Remove` and `SetText` return `ErrUnsupported`, and
  change nothing, when the block holds a picture, a note, a comment, a tracked change, a
  page break typed in the text or half of a field or bookmark. `Remove` also refuses the
  end of a section; `SetText`, content controls.
- A "page break before" stays: removing that paragraph leaves an empty one holding it.
- `SetText` drops the links and fields of the old text and keeps the bookmarks.
- `SetStyle` only changes what you set; it cannot turn something off.
- `Replace` does not reach across a line break, a tab or a field; in `.odt`, nor across
  several spaces in a row.
- A reference to removed content is dead: methods return `ErrInvalidReference`, and adding
  to it makes `Save` return the same.
- Word takes two tables with nothing between them for one, so in `.docx` an empty paragraph
  is put or kept there.
- What goes `After` the last block of a section, or `Before` its first one, stays in that
  section. The new block may then be the one that holds the section, so `Remove` refuses it.

### Rows of a table

```go
for _, block := range body.Blocks() {
	table, ok := block.(lauda.Table)
	if !ok {
		continue
	}
	cells := table.AddRow().Cells() // a row like the last one, with empty cells
	cells[0].AddText("Total")
	cells[1].AddText("42")
	err = table.Rows()[1].Remove()
}
```

- In a table that is already in the document, the new row copies the last one: widths,
  borders, shading, merged columns, alignment and the formatting of the text. Fill it
  through `Cells()`; `AddCell` there makes `Save` return `ErrUnsupported`.
- The first text added to an empty cell goes into its empty paragraph and keeps its
  formatting. What you set in a `TextStyle` or `ParagraphStyle` wins; a named paragraph
  style replaces the formatting of the text.
- The new row is not part of a vertical merge. It is a header row only if you ask for it
  and the table has nothing but header rows; otherwise asking makes `Save` fail.
- Removing the first row of a merged cell moves the cell and its content down. Removing the
  last row removes the table.
- `Row.Remove` refuses what `Remove` refuses.
- To repeat a row of a template with marks, use [`RepeatRow`](#-repeat-rows-and-blocks).
- **Not yet**: inserting a row between others, and inserting or removing columns.

## 🖼️ Images

PNG, JPEG and GIF, given as bytes:

```go
photo, err := os.ReadFile("photo.jpg")
if err != nil {
	return err
}

// In the place of ${photo}, wherever it is: body, table, header or footer.
doc.SetImage("photo", photo, lauda.ImageStyle{Width: lauda.Cm(6)})

// Or as new content; a cell per picture makes a gallery.
cell.AddImage(photo, lauda.ImageStyle{Height: lauda.Cm(4)})
```

An image may also float, with the text going around it, behind it or under it:

```go
p.AddImage(photo, lauda.ImageStyle{Width: lauda.Cm(4), Wrap: lauda.WrapSquare, Align: lauda.AlignRight})

// A watermark: behind the text, in the middle of every page that shows this header.
header.AddImage(draft, lauda.ImageStyle{
	Wrap: lauda.WrapBehind, FromPage: true, Align: lauda.AlignCenter, VAlign: lauda.VAlignMiddle,
})
```

`X` and `Y` place it exactly, from the column and the paragraph or, with `FromPage`, from
the corner of the sheet. The image is not made paler: give a faded one for a watermark.

- Without a size the picture keeps its pixel size, reduced to fit the page.
- With only `Width` or `Height` the proportion is kept. With both, it fits inside that box;
  set `Stretch` to use the exact size.
- The same picture used many times is stored once. Large photos are not resampled.

## 📐 Pages, headers and footers

```go
page, err := doc.Section()
if err != nil {
	return err
}
page.SetPage(lauda.PageStyle{
	Size:    lauda.A4,
	Margins: &lauda.Margins{Top: lauda.Cm(2.5), Right: lauda.Cm(2), Bottom: lauda.Cm(2), Left: lauda.Cm(3)},
})

footer, err := page.Footer() // or Header(); lauda.FirstPage and lauda.EvenPages too
if err != nil {
	return err
}
footer.AddParagraph().AddText("Page ").AddPageNumber().AddText(" of ").AddPageCount()

// What comes next starts on a new, landscape page.
doc.AddSection(lauda.PageStyle{Orientation: lauda.Landscape})
```

A section may also have columns, borders around the text and its own way of numbering
the pages:

```go
doc.AddSection(lauda.PageStyle{
	Columns:      2, // ColumnGap changes the space between them
	NumberFormat: lauda.FormatLowerRoman,
	Borders:      lauda.AllBorders(lauda.Border{Color: "1565C0"}),
})
```

In `.docx` only, `Continuous: true` starts the section on the same page, and `VAlign`
places the text between the top and bottom margins; a `.odt` returns `ErrUnsupported`.

A new section shows the headers and footers of the previous one. Asking it for one gives
an empty one of its own, also after the file was saved and opened again.

## 🎨 Styles and lists

```go
doc.SetDefaultText(lauda.TextStyle{Font: "Arial", Size: 11})
doc.DefineStyle(lauda.NamedStyle{
	Name:      "Remark",
	Paragraph: lauda.ParagraphStyle{IndentLeft: lauda.Cm(0.5)},
	Text:      lauda.TextStyle{Italic: true, Color: "757575"},
})

body.AddHeading(1, "Findings")
body.AddParagraph(lauda.ParagraphStyle{Style: "Remark"}).AddText("Dates count from issue.")

steps := body.AddList(lauda.ListStyle{Kind: lauda.Numbers})
steps.AddItem().AddText("Replace the swivel eye.")
steps.AddItem(1).AddText("Use the same maker.") // one level in
```

- A list may say how each depth looks: a symbol, or a number with its format and the text
  around it. `Indent` is where the text starts and `Hanging` the room the number has
  before it, which a long one needs.

  ```go
  body.AddList(lauda.ListStyle{Kind: lauda.Numbers, Levels: []lauda.ListLevel{
  	{Format: lauda.FormatUpperRoman, Pattern: "Chapter %", Indent: lauda.Cm(3), Hanging: lauda.Cm(2.5)},
  	{Format: lauda.FormatDecimal, Parents: true, Indent: lauda.Cm(4)}, // I.1., I.2.
  	{Bullet: "–", Indent: lauda.Cm(5)},
  }})
  ```
- A style is found by its name or id; `doc.Styles()` lists them.
- The built in headings are "Heading 1" to "Heading 9" in both formats.
- `DefineStyle` with the name of an existing style replaces its whole definition. A style
  cannot be based on itself, directly or through its parents.
- `SetDefaultText` is the base of the document: styles that set a font or size still win.
- An empty value means "inherit". There is no way yet to turn bold off over a style that
  says otherwise; for a space of zero there are `NoSpaceBefore` and `NoSpaceAfter`.
- Each `AddList` counts on its own; levels go from 0 to 8.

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

- The table of contents is written when the document is saved, so it may come before the
  headings it lists. Each entry is a link.
- Page numbers of the entries: LibreOffice shows them in `.odt`. In `.docx` they stay
  empty until the editor updates the table (in Word, select it and press F9).
  `SetUpdateFields(true)`, of `*docx.Document`, makes Word offer to do it on opening.
- Bookmark names start with a letter and have letters, digits and `_`, up to 40. Two
  that differ only in upper and lower case count as the same.
- Notes are accepted only in the body, not in headers, footers or other notes.

## 📝 Review and forms

```go
body.AddText("Rejected").AddComment("Anna").AddText("Check the measurement.")

comments, _ := doc.Comments() // author, date and text
changes, _ := doc.Changes()   // pending tracked changes
doc.AcceptChanges()           // or doc.RejectChanges()
doc.RemoveComments()
```

The library reads, accepts and rejects tracked changes; it does not record new ones.

Content controls are a Word feature, so they live in `docx`:

```go
doc, _ := docx.Open("form.docx")
controls, _ := doc.Controls()             // tag, title, type and value
doc.SetControl("customer", "Acme Ltd.")  // by tag or title
```

Text, rich text, date and list controls can be filled. Check boxes, pictures, controls
holding tables and controls bound to data return `ErrUnsupported`. The `Type` of a control
has constants, such as `docx.ControlDate`.

## ⚠️ Errors

Opening, reading and saving return errors to be checked with `errors.Is`. The methods that
build content return no error, so calls can be chained: the first problem is kept and
returned by `Save` or `SaveFile`. `doc.Err()` shows it before that:

```go
body.AddParagraph(lauda.ParagraphStyle{Style: "Remark"}).AddText("Dates count from issue.")
if err := doc.Err(); err != nil {
	return err // such as a style the document does not have
}
```

What can only be judged at the end, such as a table without cells, shows on `Save` alone.

| Error | When |
|---|---|
| `ErrNotZip`, `ErrMalformedXML`, `ErrDTD`, `ErrTooDeep` | the file is damaged or refused |
| `ErrTooLarge`, `ErrUnsafeName` | a safety limit was hit (see `WithLimits`) |
| `ErrWrongFormat`, `ErrEncrypted` | not the expected format, or password protected |
| `ErrInvalidStyle`, `ErrUnknownStyle` | a value or style name cannot be used |
| `ErrInvalidImage` | not a PNG, JPEG or GIF, or a truncated one |
| `ErrInvalidReference` | bad link or bookmark, a mark given two different values, or a block mark without its pair |
| `ErrUnsupported` | the library does not do this for this document |
| `ErrPartNotFound` | the package lacks a file it refers to |

A document is not safe for use by several goroutines at once; open one per request.

## ↔️ Where the formats differ

The code is the same; a few results are not, because the formats work differently.

| Subject | `.docx` | `.odt` |
|---|---|---|
| Header of a new section | shared with the previous one until it gets its own | copied: later changes do not follow, and `Text` and `SetValues` see both. If LibreOffice saves the file, the copy counts as a header of its own |
| First and even pages | show only what you put in them | set both header and footer to be sure of the result |
| `FirstNumber` in the first section | any time | after the section has a paragraph or table |
| Page numbers in a table of contents | empty until the editor updates it | shown by LibreOffice |
| Rejecting a change of formatting | supported, except of numbering and merged cells | `ErrUnsupported` |
| Content controls | `Controls`, `SetControl` | — |
| Continuous sections, vertical alignment of pages | supported | `ErrUnsupported` |
| Table styles of the document (`TableStyle.Style`) | supported | `ErrUnsupported` |
| Text of a cell from the bottom up | in the format | an extension of LibreOffice: other programs may show it another way |
| `SetBlock` and block marks inside a list item | supported | `ErrUnsupported` |
| A table added beside a list item | goes between the items | `Save` returns `ErrUnsupported` |
| Strict variant of the format | creation not supported | — |
| Rows or cells that are alike, written once | not in the format | one `Row` or `Cell` stands for all: a change shows in each, `Document.Text` shows it once and `Row.Remove` takes one away |
| A paragraph of more than 1,048,576 spaces | — | `Document.Text` and `Replace` return `ErrTooLarge`; `Paragraph.Text` returns `""` |

## 🔧 How it works

A `.docx` or `.odt` file is a ZIP full of XML. Lauda does not convert it into a model of
its own and back, which would drop whatever the model does not know. It edits the XML tree
of the file itself and rewrites only the nodes that changed.

`Parts()` lists the files of that ZIP and `Part(name)` returns one as it would be saved:
what is left for saving, such as writing a table of contents, is done first.

```text
lauda            interfaces, options, measures, errors
├── docx         WordprocessingML
├── odt          OpenDocument
└── internal
    ├── document   behaviour both formats share
    ├── xmltree    XML tree that keeps the original bytes
    └── pack       ZIP, content types, manifest, safety limits
```

## 🚦 Status

**Lauda 1.0** creates and edits Word and OpenDocument text files in Go, enough for systems
that produce reports, proposals, contracts and forms. The [changelog](CHANGELOG.md) tells
what each version changed.

**It does**, in `.docx` and `.odt`:

- open and save without losing content, read the text;
- fill templates with plain or formatted text, pictures and whole blocks, repeating rows
  and blocks, with the delimiters you choose;
- create paragraphs, headings, tables, lists with their own numbering, styles, inline and
  floating images, watermarks, pages with columns and borders, headers, footers, links,
  bookmarks, notes and tables of contents;
- walk through paragraphs and tables, remove, insert and change them, remove and append
  table rows, and read and set the document properties;
- add and read comments, accept or reject tracked changes;
- fill content controls (`.docx`).

What only one format can do is listed in [Where the formats differ](#%EF%B8%8F-where-the-formats-differ).

**How it is checked:** automated tests, the official schemas of both formats and
LibreOffice. Sample files of this version open in Microsoft Word without errors or repairs;
not every feature has been compared there by eye. If Word shows something differently from
what you asked, please open an issue.

**Compatibility:** code written for 1.0 keeps working in every 1.x. New versions may add
functions, struct fields and interface methods (the interfaces cannot be implemented
outside the library), so fill structs by field name. Fixes may change the XML written.

## 🗺️ Roadmap

Ideas for later 1.x versions, with no order or date:

- [ ] **Templates**: a merged cell that grows with a repeated list
- [ ] **Editing**: insert a row between others, insert and remove columns, read and change
  the formatting of each stretch of text
- [ ] **Styles**: define table styles (an existing one of a `.docx` can already be used)
- [ ] **Forms**: check boxes and picture controls, creating controls, date fields
- [ ] **Import**: HTML
- [ ] **Drawing**: text boxes, shapes, charts, equations
- [ ] **Review**: record tracked changes, reply to comments, protect a document

**Not goals**: exporting to PDF (convert the file with a tool made for that), the old `.doc`
format, RTF, macros and embedded objects.

## 🧪 Development

```bash
go test ./...
go run ./examples/report examples/output-report.docx
go run ./examples/report examples/output-report.odt
```

One test checks what is written against the schemas of the two formats. It needs
`xmllint` and the schemas, which are not in the repository, and is skipped without them:

```bash
LAUDA_DOCX_XSD=path/to/all.xsd LAUDA_ODT_RNG=path/to/OpenDocument-v1.4-schema.rng go test ./...
```

Another test cuts, repeats and moves the elements of the test files around, and checks
that nothing panics and that what is saved opens again. It tries a small fixed set on
every run; ask for more, for another set, or for documents of your own to be mutated
too, before a release:

```bash
LAUDA_MUTATIONS=2000 LAUDA_MUTATION_SEED=7 go test -run Mutated -timeout 30m .
LAUDA_MUTATIONS=100 LAUDA_CORPUS=/some/folder go test -run Mutated -timeout 30m .
```

The benchmarks show whether the cost still grows in line with the size of the document:

```bash
go test -run '^$' -bench . -benchmem
```

## 📜 License

[MIT](LICENSE) © Augusto César da Costa Marques
