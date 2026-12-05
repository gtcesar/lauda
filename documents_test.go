// These tests use the public API the way a user of the library would. The
// package name ends in _test so that only exported things are reachable.
package lauda_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/docx"
	"github.com/gtcesar/lauda/internal/xmltree"
	"github.com/gtcesar/lauda/odt"
)

// openAs picks the format package by the file extension.
func openAs(path string) (lauda.Document, error) {
	switch filepath.Ext(path) {
	case ".docx":
		return docx.Open(path)
	default:
		return odt.Open(path)
	}
}

// contents maps every file of a ZIP to its decompressed content.
func contents(t *testing.T, data []byte) map[string]string {
	t.Helper()
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	parts := map[string]string{}
	for _, f := range r.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		content, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		parts[f.Name] = string(content)
	}
	return parts
}

func isXML(name string) bool {
	return strings.HasSuffix(name, ".xml") || strings.HasSuffix(name, ".rels") || strings.HasSuffix(name, ".rdf")
}

// checkDocument is the promise of version 0.1: saving changes no part, and every
// XML part goes through the node tree and comes out identical.
func checkDocument(t *testing.T, path string) {
	t.Helper()
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := openAs(path)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}

	saved := filepath.Join(t.TempDir(), "saved"+filepath.Ext(path))
	if err := doc.SaveFile(saved); err != nil {
		t.Fatalf("%s: save: %v", path, err)
	}
	result, err := os.ReadFile(saved)
	if err != nil {
		t.Fatal(err)
	}

	want, got := contents(t, original), contents(t, result)
	if len(got) != len(want) {
		t.Fatalf("%s: %d parts, want %d", path, len(got), len(want))
	}
	for name, content := range want {
		if got[name] != content {
			t.Errorf("%s: part %s changed", path, name)
		}
		if !isXML(name) || content == "" {
			continue
		}
		tree, err := xmltree.Parse([]byte(content))
		if err != nil {
			t.Errorf("%s: %s: %v", path, name, err)
			continue
		}
		if string(tree.Bytes()) != content {
			t.Errorf("%s: %s does not come out of the tree identical", path, name)
		}
	}

	// What was saved must open again.
	if _, err := openAs(saved); err != nil {
		t.Errorf("%s: reopen: %v", path, err)
	}
}

func TestSaveWithoutChangesKeepsEveryPart(t *testing.T) {
	files, err := filepath.Glob("testdata/*")
	if err != nil || len(files) == 0 {
		t.Fatalf("no test files: %v", err)
	}
	for _, path := range files {
		t.Run(filepath.Base(path), func(t *testing.T) { checkDocument(t, path) })
	}
}

// Optional check against a folder of documents of your own:
// LAUDA_CORPUS=/some/folder go test -run Corpus -v
func TestCorpus(t *testing.T) {
	root := os.Getenv("LAUDA_CORPUS")
	if root == "" {
		t.Skip("set LAUDA_CORPUS to check a folder of documents")
	}
	count := 0
	filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && (filepath.Ext(path) == ".docx" || filepath.Ext(path) == ".odt") {
			count++
			checkDocument(t, path)
		}
		return nil
	})
	t.Logf("%d documents checked", count)
}

func TestDocxStructure(t *testing.T) {
	doc, err := docx.Open("testdata/minimal.docx")
	if err != nil {
		t.Fatal(err)
	}
	if doc.Format() != lauda.DOCX || doc.MainPart() != "word/document.xml" {
		t.Errorf("format %s, main part %s", doc.Format(), doc.MainPart())
	}
	rels, err := doc.Relationships(doc.MainPart())
	if err != nil || len(rels) != 2 {
		t.Fatalf("relationships = %v, %v", rels, err)
	}
	if got, _ := doc.ContentType("word/media/banner.png"); got != "image/png" {
		t.Errorf("image type = %q", got)
	}
	if !slices.Contains(doc.Parts(), "word/header1.xml") {
		t.Errorf("parts = %v", doc.Parts())
	}
}

func TestOdtStructure(t *testing.T) {
	doc, err := odt.Open("testdata/minimal.odt")
	if err != nil {
		t.Fatal(err)
	}
	if doc.Format() != lauda.ODT || doc.MediaType() != "application/vnd.oasis.opendocument.text" {
		t.Errorf("format %s, type %s", doc.Format(), doc.MediaType())
	}
	if entries, err := doc.Manifest(); err != nil || len(entries) < 4 {
		t.Errorf("manifest = %v, %v", entries, err)
	}
}

// The three ways of opening give the same document.
func TestOpenBytesAndReader(t *testing.T) {
	data, err := os.ReadFile("testdata/minimal.docx")
	if err != nil {
		t.Fatal(err)
	}
	fromBytes, err := docx.OpenBytes(data)
	if err != nil {
		t.Fatal(err)
	}
	fromReader, err := docx.OpenReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	// Changing the caller's slice must not affect the open document.
	clear(data)
	var a, b bytes.Buffer
	if err := fromBytes.Save(&a); err != nil {
		t.Fatal(err)
	}
	if err := fromReader.Save(&b); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a.Bytes(), b.Bytes()) {
		t.Error("different results")
	}
}

func TestSaveFileOverTheSource(t *testing.T) {
	data, err := os.ReadFile("testdata/minimal.odt")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "a.odt")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	doc, err := odt.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.SaveFile(path); err != nil {
		t.Fatal(err)
	}
	if _, err := odt.Open(path); err != nil {
		t.Fatal(err)
	}
	// No temporary file is left behind.
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Errorf("files left behind: %v", entries)
	}
}

// zipOf builds a small broken or foreign package.
func zipOf(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		io.WriteString(w, content)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestRejectsWhatIsNotTheFormat(t *testing.T) {
	spreadsheet := zipOf(t, map[string]string{
		"[Content_Types].xml": `<Types><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/></Types>`,
		"_rels/.rels":         `<Relationships><Relationship Id="r1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`,
		"xl/workbook.xml":     `<workbook/>`,
	})
	if _, err := docx.OpenBytes(spreadsheet); !errors.Is(err, lauda.ErrWrongFormat) {
		t.Errorf("spreadsheet as docx: %v", err)
	}
	if _, err := docx.Open("testdata/minimal.odt"); !errors.Is(err, lauda.ErrWrongFormat) {
		t.Errorf("odt as docx: %v", err)
	}
	if _, err := odt.Open("testdata/minimal.docx"); !errors.Is(err, lauda.ErrWrongFormat) {
		t.Errorf("docx as odt: %v", err)
	}
	if _, err := docx.OpenBytes([]byte("not a zip")); !errors.Is(err, lauda.ErrNotZip) {
		t.Errorf("plain text: %v", err)
	}
	if _, err := docx.Open("testdata/minimal.docx", lauda.WithLimits(lauda.Limits{MaxPackageSize: 10})); !errors.Is(err, lauda.ErrTooLarge) {
		t.Errorf("limit: %v", err)
	}
	encrypted := zipOf(t, map[string]string{
		"META-INF/manifest.xml": `<m:manifest xmlns:m="x"><m:file-entry m:full-path="content.xml"><m:encryption-data/></m:file-entry></m:manifest>`,
		"content.xml":           "encrypted",
	})
	if _, err := odt.OpenBytes(encrypted); !errors.Is(err, lauda.ErrEncrypted) {
		t.Errorf("with password: %v", err)
	}
}
