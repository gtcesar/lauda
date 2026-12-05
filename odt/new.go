package odt

// A blank document: the smallest set of parts the editors accept.

import (
	"bytes"
	"strings"

	"github.com/gtcesar/lauda/internal/pack"
)

// declarations lists the namespaces for the root of a new part.
func declarations() string {
	var all strings.Builder
	for _, ns := range namespaces {
		all.WriteString(` xmlns:` + ns.prefix + `="` + ns.uri + `"`)
	}
	return all.String()
}

// New returns an empty document: A4 with 2 cm margins and Calibri 11, the same
// as a new .docx.
func New() (*Document, error) {
	const header = `<?xml version="1.0" encoding="UTF-8"?>` + "\n"
	parts := []struct{ name, content string }{
		{"mimetype", textType},
		{pack.ManifestName, header + `<manifest:manifest xmlns:manifest="urn:oasis:names:tc:opendocument:xmlns:manifest:1.0" manifest:version="1.4">` +
			`<manifest:file-entry manifest:full-path="/" manifest:version="1.4" manifest:media-type="` + textType + `"/>` +
			`<manifest:file-entry manifest:full-path="content.xml" manifest:media-type="text/xml"/>` +
			`<manifest:file-entry manifest:full-path="styles.xml" manifest:media-type="text/xml"/></manifest:manifest>`},
		{contentName, header + `<office:document-content` + declarations() + ` office:version="1.4">` +
			`<office:automatic-styles></office:automatic-styles><office:body><office:text></office:text></office:body></office:document-content>`},
		{stylesName, header + `<office:document-styles` + declarations() + ` office:version="1.4"><office:styles>` +
			`<style:default-style style:family="paragraph"><style:text-properties fo:font-family="Calibri" fo:font-size="11pt" style:font-size-asian="11pt" style:font-size-complex="11pt"/></style:default-style>` +
			`<style:style style:name="Standard" style:family="paragraph"/></office:styles>` +
			`<office:automatic-styles><style:page-layout style:name="LLayout0"><style:page-layout-properties fo:page-width="21cm" fo:page-height="29.7cm" style:print-orientation="portrait" style:num-format="1" fo:margin-top="2cm" fo:margin-bottom="2cm" fo:margin-left="2cm" fo:margin-right="2cm"/></style:page-layout></office:automatic-styles>` +
			`<office:master-styles><style:master-page style:name="Standard" style:page-layout-name="LLayout0"/></office:master-styles></office:document-styles>`},
	}
	p := pack.New()
	for _, part := range parts {
		if err := p.Set(part.name, []byte(part.content)); err != nil {
			return nil, err
		}
	}
	var b bytes.Buffer
	if err := p.Write(&b); err != nil {
		return nil, err
	}
	return OpenBytes(b.Bytes())
}
