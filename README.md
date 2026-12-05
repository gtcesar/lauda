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

```go
package main

import (
	"log"

	"github.com/gtcesar/lauda/docx" // .../odt works the same way
)

func main() {
	doc, err := docx.Open("input.docx")
	if err != nil {
		log.Fatal(err)
	}
	if err := doc.SaveFile("output.docx"); err != nil {
		log.Fatal(err)
	}
}
```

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
| 0.2 | read text, template marks and values | ⏳ |
| 0.3 | paragraphs, formatting and tables | |
| 0.4 | images | |
| 0.5 | pages, headers, footers, page numbers | |
| 0.6 | named styles and lists | |
| 0.7 | `.odt` parity for document creation | |
| 0.8 | links, bookmarks, notes, table of contents | |
| 0.9 | comments, tracked changes, content controls | |
| 1.0 | stable API | |

## 🧪 Development

```bash
go test ./...
```

Documents saved by the tests have been opened with LibreOffice. Microsoft Word has not
been verified yet.

## 📜 License

[MIT](LICENSE) © Augusto César da Costa Marques
