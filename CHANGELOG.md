# Changelog

## 1.2.0 — 2026-12-11

### Added

- `ListLevel.Hanging` is the room the symbol or the number of a list has before the
  text. A long pattern, such as "Chapter %", needs more than the usual 0.635 cm, or the
  text of the item starts further right than `Indent`. A hanging larger than the indent
  makes `Save` return `ErrInvalidStyle`.

### Changed

- Large documents are much faster to build: the cost now grows with the size of the
  document, not with its square. `RepeatRow` with 16,000 rows takes about a tenth of the
  time and a small part of the memory it took, and adding 16,000 paragraphs one by one is
  ten to fifteen times faster. `AddRow` on a table that was already in the document no
  longer reads the whole table for each row: 8,000 rows went from seconds to a few
  hundredths of one. What is written is the same, byte for byte.
- Long documents written by an editor, with thousands of paragraphs and of automatic
  styles, are faster to work on. In one of 16,000 paragraphs, reading the style and the
  heading level of every paragraph went from about a second to a few hundredths, each
  picture added to an `.odt` from 0.14 s to 3 ms, `Sections` and `AddSection` of an `.odt`
  from 0.15 s to less than 10 ms, and saving it with a table of contents takes a third
  of the time or less.
- `Limits.MaxRatio` applies to parts above 16 MiB, not 1 MiB. A long document of similar
  rows or paragraphs compresses hundreds to one in a few megabytes, and a document
  written by the library itself could be refused when opened again. The limits on the
  size of each part and of the whole content still protect against a zip bomb.

### Fixed

- `RepeatRow` returns `ErrUnsupported` instead of panicking for a mark in a row written
  straight inside a cell, with no table of its own, as a damaged or crafted file may have.

## 1.1.0 — 2026-12-05

### Added

- `ParagraphStyle.NoSpaceBefore` and `NoSpaceAfter` leave no space around a paragraph, even
  if a named style or the document gives some. Giving one together with the length of the
  same side makes `Save` return `ErrInvalidStyle`.

## 1.0.1 — 2026-12-05

Fixes from two independent reviews of 1.0.0.

### Changed

- `UnderlineDefault` is the new zero value of `UnderlineStyle`, so `UnderlineSingle` now
  underlines by itself, as the other lines do. The numbers of the constants moved by one:
  code that uses their names is not affected.
- Styles that were ignored now make `Save` return `ErrInvalidStyle`: an unknown paragraph
  alignment or page orientation, a justified table, `ListStyle.Start` above 1 on a first
  level with a bullet, and an invalid `ListStyle` on a list that gets no items.

### Fixed

- A document that writes a namespace under a second prefix no longer gets a repeated
  element or attribute when pages, rows or lists are changed.
- `SetImage` changes nothing when one of the parts holding the mark cannot take a picture.
- A floating image placed too far away is refused instead of making an invalid file.
- A picture without a size fits the column of its own section, not of the last one.
- Columns under a merged title keep the widths of their own cells.
- In `.odt`, `ColumnGap` set before `Columns` is kept, and single underline or strike
  replaces a double one coming from the text around a mark.
- In `.docx`, the languages of Asian and right to left text survive `SetInline`, and a
  font also applies to Asian text, as it now does in `.odt` too.
- Outer numbers stop at a level with a bullet, and a bullet no longer passes the left
  margin when its indent is small.
- A name given with only the opening delimiter is not read as the mark.

## 1.0.0 — 2026-12-05

First stable version: from here on, 1.x versions do not break code written for 1.0.

### Fixed

- In `.docx`, a new section keeps the way the previous one writes page numbers.

### Added

- `TextStyle`: `UnderlineStyle` (double, thick, dotted, dashed, wavy, words only),
  `DoubleStrike`, `LetterSpacing`, `Hidden` and `Language`.
- `ParagraphStyle`: `KeepLines`, `WidowControl` and `ContextualSpacing`.
- `WithDelimiters` opens a template whose marks are written another way, such as `{{name}}`.
- `PageStyle`: `Columns`, `ColumnGap`, `Borders`, `NumberFormat` and, for `.docx`,
  `VAlign` and `Continuous`. A picture added to a page of columns fits one of them.
- `ListStyle.Levels`: symbol, number format, text around the number, outer numbers and
  indent of each depth. `ListStyle` can no longer be compared with `==`.
- `TableStyle.FixedLayout` and, for `.docx`, `TableStyle.Style`; `RowStyle.ExactHeight`;
  `CellStyle.Direction`.
- Floating images: `ImageStyle` has `Wrap`, `X`, `Y`, `FromPage`, `Align` and `VAlign`. An
  image behind the text of a header is a watermark.
- `docx.Document.SetUpdateFields` asks Word to update the fields when opening.

## 0.21.0 — 2026-12-05

### Changed

- In `.docx`, `Paragraph.Style` and `Styles` return "Heading 1" to "Heading 9" for the
  built in headings, as in `.odt`, instead of "heading 1". The file keeps the names Word
  knows. Code that compares with the old spelling has to follow.

### Fixed

- A new `.odt` table with no `TableStyle.Width` is as wide as its columns, as in a `.docx`.
  Until now it filled the page. With a column of no width it still does.
- In `.odt`, a centred or right aligned table that starts a section no longer loses the
  section.
- Writing through two references to the same empty cell no longer loses what one of them
  wrote. Writing to the empty paragraph a table has replaced makes `Save` fail instead of
  losing the text.
- `Row.Remove` no longer writes a merged cell over content hidden under it in the row
  below: it returns `ErrUnsupported`.
- In `.odt`, `Row.Remove` no longer changes the table before failing on a row of too many
  columns, nor repeats `xml:id` values.
- In a new table, removing the row where a `RowSpan` starts, with no row after it, no
  longer leaves the next rows continuing a merge that is gone.
- In `.docx`, a row added after a vertical merge looks like the cell that starts the merge.
- A `RepeatRow` or `RepeatBlock` that gives up no longer leaves in the `.docx` the comments
  and notes written by the copies.
- `RepeatBlock` no longer drops a bookmark that is in the paragraph of a block mark: it
  returns `ErrUnsupported`.
- In `.docx`, `SetText` on an empty paragraph with a bookmark keeps its formatting.
- `SetBlock` no longer drops a bookmark that is in the paragraph of the mark: it returns
  `ErrUnsupported`.
- `SetStyle` no longer writes an attribute twice when the document names the same namespace
  with another prefix.
- In `.odt`, a comment no longer gets headings or tables, which made the file invalid: a
  heading style stays on an ordinary paragraph and a table makes `Save` fail.
- In `.docx`, `RepeatBlock` no longer leaves two tables touching, which other programs read
  as one.
- In `.docx`, `SetInline` and `SetBlock` call `build` once for a text box written twice, for
  newer and older programs. Until now two comments were made, and a bookmark made `Save` fail.
- In `.odt`, repeated sections get names of their own.
- In `.odt`, a style defined with the name of one made for hand formatting no longer takes
  its look.
- A part is no longer declared twice in `[Content_Types].xml`.
- `SetInline` and `SetBlock` return the error of something `build` could not do, and change
  nothing. Until now they reported success and `Save` failed afterwards.
- A header row after an ordinary one is refused with `ErrUnsupported`. Until now it was
  written where it would not repeat.
- Negative widths and heights of tables, rows and cells, and unknown alignments, are refused
  with `ErrInvalidStyle`.
- In `.odt`, `Paragraph.Replace` returns `ErrTooLarge` for a paragraph that would expand to
  too many spaces, and `Paragraph.Text` returns nothing instead of part of it.
- `Keywords` made only of commas keeps the keywords of the document, in both formats.
- `SetProperties` with nothing to write creates no part.
- In `.odt`, removing a paragraph that breaks the page keeps the break without its borders
  and background.
- In `.docx`, what is added after a block keeps its order when a table was inserted first.
- In `.odt`, changing only the indent of a paragraph leaves its tab stops, its own and those
  of its style, where they were on the page.
- In `.odt`, a paragraph with a style based on a heading style is a heading, as in a
  `.docx`: it has a `HeadingLevel` and is in the table of contents.
- `SetInline` and `SetImage` no longer slow down, nor use gigabytes of memory, with
  thousands of marks in one paragraph.
- What `Before` and `After` write at the end or the start of a section stays in the section
  of the block it was written beside. In `.docx`, `After` the last paragraph of a section
  went to the next one; in `.odt`, `Before` the first block of a section went to the
  previous one.
- In `.odt`, `Row.Remove` on a row written once for several refuses what it refuses of any
  other row, such as a picture.

## 0.20.0 — 2026-12-05

### Added

- `CellStyle` has `Borders`, side by side, and `Margins`. `.docx` and `.odt`.

### Changed

- In a new `.odt` table, two cells that touch share one line, as in a `.docx`. Until now
  the lines of a framed table could be drawn twice.

## 0.19.0 — 2026-12-05

### Added

- `ParagraphStyle` has `IndentRight`, `IndentFirstLine` (negative for a hanging indent),
  `LineSpacing`, `Tabs`, `Borders` and `Background`. `.docx` and `.odt`.
- The types `Tab`, `TabAlign`, `TabLeader`, `Border` and `Borders`, and `AllBorders`.

### Changed

- **Breaking:** with the list of tab stops, `ParagraphStyle` and `NamedStyle` can no longer
  be compared with `==`.

## 0.18.0 — 2026-12-05

### Added

- `TextStyle` has `Background`, `Position` (superscript and subscript), `Caps` and
  `SmallCaps`. `.docx` and `.odt`.

## 0.17.0 — 2026-12-05

### Added

- `Row.Remove`, in `.docx` and `.odt`.
- `AddRow` on a table obtained from `Blocks`: the new row copies the last one, with its
  cells empty. Until now `Save` returned `ErrUnsupported`.

### Changed

- The first text added to an empty cell obtained from `Row.Cells` goes into its empty
  paragraph, keeping the formatting of it. Until now a formatted empty paragraph stayed
  above the new one.

## 0.16.0 — 2026-12-05

### Added

- Change what a document already has: `Block` has `Remove`, `Before` and `After`;
  `Paragraph` has `Replace`, `SetText` and `SetStyle`. `.docx` and `.odt`.

### Fixed

- A cell obtained from `Row.Cells` no longer drops its empty paragraph if something was
  written in it before the first block was added to the cell.

## 0.15.0 — 2026-12-05

### Added

- `Container.Blocks` lists the paragraphs and tables of the body, a cell, a header or a
  footer. `Paragraph` has `Text`, `Style` and `HeadingLevel`; `Table` has `Rows` and `Row`
  has `Cells`. New type `Block`.
- `Properties` and `SetProperties`: title, subject, author, keywords, description and
  dates. `.docx` and `.odt`.

### Notes

- A table or row obtained by walking does not take new rows or cells yet: `Save` returns
  `ErrUnsupported`. This includes a table built a moment before and found again by
  `Blocks`.

## 0.14.0 — 2026-12-05

### Added

- `RepeatRow` repeats rows joined by a vertical merge: the group is repeated as a whole. It
  used to return `ErrUnsupported`. Still refused: a merge that joins header rows to others,
  or rows kept apart in the file. `.docx` and `.odt`.

## 0.13.0 — 2026-12-05

### Added

- `SetInline` replaces a mark in the middle of a line with formatted text, links, pictures,
  page numbers, bookmarks, notes and comments. What is added starts with the formatting of
  the mark. Also in `Fragment`. `.docx` and `.odt`.

## 0.12.0 — 2026-12-05

### Added

- `RepeatRow` repeats a table row of a template for each item of a list, and
  `RepeatBlock` what is between `${name}` and `${/name}`. Zero times removes it. Each copy
  is filled through a `Fragment`. `.docx` and `.odt`.

### Fixes

- `.docx`: the text of new tables no longer touches the borders. Cells get the left and
  right margin of Word, 0.19 cm, as `.odt` already did. Tables that were already in a
  document are not changed.

## 0.11.0 — 2026-12-05

### API

- Breaking: only lauda implements its interfaces (`Document`, `Editor`, `Container`,
  `Paragraph`, `Table`, `Row`, `Cell`, `Section`, `List`). A test double embeds one.
- Breaking: `Config`, `NewConfig` and `Length.Twips` are gone; they served the library
  itself. `Option` and `WithLimits` work as before.
- Breaking: `docx.Control.Type` is a `ControlType`, with constants. Comparing it with a
  string still compiles.
- `Err()` returns the first problem of the methods that build content, before `Save`.

### Fixes

- `SetBlock` no longer discards a picture, note, comment or break that shares the
  paragraph of the mark: it returns `ErrUnsupported` and changes nothing. A "page
  break before" is kept, and a broken part no longer causes a panic.
- `.odt`: rejecting insertions that overlap removes all of them; marks out of order
  give `ErrUnsupported`; rejecting a deletion no longer turns a heading into a
  paragraph; deleted comments are not listed.
- `.docx`: a value with line breaks keeps what shares the text element with the mark;
  a header that points back to the body is not read twice.
- `SaveFile` keeps the permissions of the file it replaces, and a new file follows
  the umask.
- Breaking: input that used to produce an invalid file, or was ignored in silence, is now
  an error: negative sizes, spaces and spans; a table without rows or a row without cells;
  merged cells that overlap; a style that would be based on itself; a truncated image;
  one mark given two different values to `SetValues`.
- `DefineStyle`, `SetDefaultText` and `AddSection` return the error of an invalid style
  instead of `nil`.
- A table of contents placed in a header keeps the bookmarks of the headings, and its
  title with several spaces no longer makes an invalid `.odt`.
- `.docx`: filling an empty content control that stands among paragraphs or in a cell
  creates the paragraph it needs; a new style no longer takes the id of a table or list
  style.
- `.odt`: whether a header is still the copy of the previous section is recorded in the
  file, so it behaves the same after reopening. A section added to an empty document no
  longer loses the first one; a list or table of contents that opens a section no longer
  leaves a blank line; a resumed list continues its own numbering; a centred or right
  aligned table without width is aligned; `Changes` includes spaces, tabs and line
  breaks; `Text` no longer shortens long runs of spaces (beyond about a million in one
  part it returns `ErrTooLarge`).
- `.docx`: part names are found whatever their case; content repeated for older programs
  (`mc:Fallback`) is read and counted once and filled in both copies, content controls
  included; rejecting a change of numbering returns `ErrUnsupported`; cells merged down
  keep their background.
- Reading the sections of a document no longer changes it.
- The table of contents takes the page width of its section as it is when saving.
- Comment dates without a time zone are read as local time.
- Breaking: bookmark names that differ only in case are refused.
- Adding many links or pictures no longer costs the square of their number: the index
  files of the package stay in memory while the document is edited. 2000 links in a
  `.docx` went from 12 s and 14 GB allocated to 13 ms and 32 MB.

## 0.10.0 — 2026-12-05

- Breaking: internal helpers that `docx.Document` and `odt.Document` exposed by
  accident are gone: `Alone`, `BeforeSave`, `Changed`, `Fail`, `Line`, `PlainText`,
  `ReplaceMarks`, `Tree`, `Use` and the field `Package`. Nothing documented changed.

## 0.9.1 — 2026-12-05

- Tests, examples and test files in English.
- Runnable examples in the package documentation.
- New README.

## 0.9.0 — 2026-12-05

- `AddComment`, `Comments` and `RemoveComments`.
- Tracked changes: `Changes`, `AcceptChanges` and `RejectChanges`.
- Content controls of `.docx`: `docx.Document.Controls` and `SetControl`.
- Breaking: `Document` and `Paragraph` have new methods.

## 0.8.0 — 2026-12-05

- `AddLink` for addresses and bookmarks, `AddBookmark`, `AddFootnote` and `AddEndnote`.
- `AddTOC`: table of contents written on save, with one linked entry per heading.
- `TOCStyle` and `ErrInvalidReference`.
- Changed: `Text` of a `.docx` no longer counts the separator lines of notes.

## 0.7.0 — 2026-12-05

- `.odt` creates everything `.docx` does: text, tables, images, `SetBlock`, `SetImage`,
  pages, sections, headers, footers, page numbers, styles, headings and lists; `odt.New`.
- `lauda.Editor`, the interface both formats satisfy.

## 0.6.0 — 2026-12-05

- Named paragraph and character styles: `DefineStyle`, `Styles`, `ParagraphStyle.Style` and
  `TextStyle.Style`; `ErrUnknownStyle`.
- `AddHeading`, `SetDefaultText`, bulleted and numbered lists (`AddList`).
- Changed: `ParagraphStyle` writes only the spacing that was given.

## 0.5.0 — 2026-12-05

- Page size, orientation, margins and first page number (`Section.SetPage`).
- Headers and footers, including first and even pages; `AddPageNumber` and `AddPageCount`.
- `AddSection` and `Sections`.

## 0.4.0 — 2026-12-05

- Images in `.docx`: `SetImage` replaces a mark, `AddImage` adds to a paragraph, cell or body.
- PNG, JPEG and GIF; size by width, height or box, with the proportion kept.
- `ImageStyle`, `Px` measure and `ErrInvalidImage`.

## 0.3.0 — 2026-12-05

- Create paragraphs, formatted text and tables in `.docx`; `docx.New` for a blank document.
- `SetBlock` replaces a mark that is alone in its paragraph with any content.
- Row and column spans, with the covered cells added automatically.
- `Length` measures (`Cm`, `Mm`, `Inch`, `Pt`).

## 0.2.0 — 2026-12-04

- `Text`, `Variables`, `SetValue` and `SetValues` for `.docx` and `.odt`.
- Marks split across runs are found; headers, footers, notes and text boxes are covered.

## 0.1.0 — 2026-12-04

- Open `.docx` and `.odt` from a path, bytes or `io.ReaderAt`; save to `io.Writer` or a file.
- Package layer: content types, relationships, manifest, safety limits.
- XML node tree that preserves the original bytes of what is not changed.
