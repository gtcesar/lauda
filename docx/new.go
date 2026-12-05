package docx

// A blank document: the smallest set of parts Word and LibreOffice accept.

import (
	"bytes"

	"github.com/gtcesar/lauda/internal/pack"
)

const (
	header        = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"
	relationships = `http://schemas.openxmlformats.org/officeDocument/2006/relationships`
)

// The page is A4 with 2 cm margins, and the default font is Calibri 11.
var blank = []struct{ name, content string }{
	{pack.ContentTypesName, header + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
		`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
		`<Default Extension="xml" ContentType="application/xml"/>` +
		`<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>` +
		`<Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/></Types>`},
	{"_rels/.rels", header + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
		`<Relationship Id="rId1" Type="` + relationships + `/officeDocument" Target="word/document.xml"/></Relationships>`},
	{"word/document.xml", header + `<w:document xmlns:w="` + transitional + `" xmlns:r="` + relationships + `"><w:body>` +
		`<w:sectPr><w:pgSz w:w="11906" w:h="16838"/><w:pgMar w:top="1134" w:right="1134" w:bottom="1134" w:left="1134" w:header="567" w:footer="567" w:gutter="0"/></w:sectPr>` +
		`</w:body></w:document>`},
	{"word/_rels/document.xml.rels", header + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
		`<Relationship Id="rId1" Type="` + relationships + `/styles" Target="styles.xml"/></Relationships>`},
	{"word/styles.xml", header + `<w:styles xmlns:w="` + transitional + `"><w:docDefaults><w:rPrDefault><w:rPr>` +
		`<w:rFonts w:ascii="Calibri" w:hAnsi="Calibri" w:cs="Calibri"/><w:sz w:val="22"/><w:szCs w:val="22"/>` +
		`</w:rPr></w:rPrDefault><w:pPrDefault/></w:docDefaults>` +
		`<w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/></w:style></w:styles>`},
}

// New returns an empty document.
func New() (*Document, error) {
	p := pack.New()
	for _, part := range blank {
		if err := p.Set(part.name, []byte(part.content)); err != nil {
			return nil, err
		}
	}
	// Going through the same path as Open keeps a single way of checking.
	var b bytes.Buffer
	if err := p.Write(&b); err != nil {
		return nil, err
	}
	return OpenBytes(b.Bytes())
}
