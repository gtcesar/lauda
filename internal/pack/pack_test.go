package pack

import (
	"archive/zip"
	"bytes"
	"errors"
	"strings"
	"testing"
)

type file struct{ name, content string }

// build assembles a ZIP in memory for the tests.
func build(t testing.TB, files ...file) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for _, f := range files {
		w, err := zw.Create(f.name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(f.content))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func open(t *testing.T, data []byte) *Package {
	t.Helper()
	p, err := Open(data, Limits{})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return p
}

func save(t *testing.T, p *Package) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := p.Write(&b); err != nil {
		t.Fatalf("Write: %v", err)
	}
	return b.Bytes()
}

// rawParts returns the compressed bytes of each part.
func rawParts(t *testing.T, data []byte) map[string]string {
	t.Helper()
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	parts := map[string]string{}
	for _, f := range r.File {
		raw, err := f.OpenRaw()
		if err != nil {
			t.Fatal(err)
		}
		var b bytes.Buffer
		b.ReadFrom(raw)
		parts[f.Name] = b.String()
	}
	return parts
}

func TestUnchangedPartsKeepTheSameCompressedBytes(t *testing.T) {
	original := build(t, file{"a.xml", strings.Repeat("<a/>", 500)}, file{"dir/b.bin", "\x00\x01\x02"})
	saved := save(t, open(t, original))

	want, got := rawParts(t, original), rawParts(t, saved)
	if len(got) != len(want) {
		t.Fatalf("parts: %d, want %d", len(got), len(want))
	}
	for name := range want {
		if got[name] != want[name] {
			t.Errorf("%s changed", name)
		}
	}
}

func TestMimetypeGoesFirstStoredWithoutExtra(t *testing.T) {
	saved := save(t, open(t, build(t, file{"content.xml", "<a/>"}, file{"mimetype", "application/x-teste"})))

	// The specification fixes the positions: name at byte 30, content at byte 38.
	if string(saved[30:38]) != "mimetype" || !bytes.HasPrefix(saved[38:], []byte("application/x-teste")) {
		t.Fatalf("mimetype out of place: %q", saved[:60])
	}
}

func TestSetReplacesAndAdds(t *testing.T) {
	p := open(t, build(t, file{"a.xml", "<a/>"}))
	if err := p.Set("a.xml", []byte("<b/>")); err != nil {
		t.Fatal(err)
	}
	if err := p.Set("new/c.xml", []byte("<c/>")); err != nil {
		t.Fatal(err)
	}
	if err := p.Set("A.XML", nil); !errors.Is(err, ErrUnsafeName) {
		t.Errorf("repeated name: %v", err)
	}

	again := open(t, save(t, p))
	for name, want := range map[string]string{"a.xml": "<b/>", "new/c.xml": "<c/>"} {
		if got, err := again.Read(name); err != nil || string(got) != want {
			t.Errorf("%s = %q, %v", name, got, err)
		}
	}
	if _, err := again.Read("nothing"); !errors.Is(err, ErrPartNotFound) {
		t.Errorf("missing part: %v", err)
	}
}

// A few megabytes of the same thing are a long table, not an attack.
func TestRepetitiveContentOpens(t *testing.T) {
	rows := strings.Repeat("<row><cell/><cell/></row>", 300_000)
	p := open(t, build(t, file{"a.xml", rows}))
	if got, err := p.Read("a.xml"); err != nil || len(got) != len(rows) {
		t.Errorf("read %d bytes, %v; want %d", len(got), err, len(rows))
	}
}

func TestRejects(t *testing.T) {
	big := strings.Repeat("a", 17<<20)
	tests := map[string]struct {
		data   []byte
		limits Limits
		want   error
	}{
		"not a zip":      {[]byte("text"), Limits{}, ErrNotZip},
		"parent folder":  {build(t, file{"../x", ""}), Limits{}, ErrUnsafeName},
		"absolute":       {build(t, file{"/x", ""}), Limits{}, ErrUnsafeName},
		"backslash":      {build(t, file{`a\..\x`, ""}), Limits{}, ErrUnsafeName},
		"duplicate":      {build(t, file{"a", ""}, file{"A", ""}), Limits{}, ErrUnsafeName},
		"too many files": {build(t, file{"a", ""}, file{"b", ""}), Limits{MaxEntries: 1}, ErrTooLarge},
		"large part":     {build(t, file{"a", "12345"}), Limits{MaxPartSize: 4}, ErrTooLarge},
		"large total":    {build(t, file{"a", "123"}, file{"b", "123"}), Limits{MaxTotalSize: 5}, ErrTooLarge},
		"large package":  {build(t, file{"a", "123"}), Limits{MaxPackageSize: 10}, ErrTooLarge},
		"zip bomb":       {build(t, file{"a", big}), Limits{}, ErrTooLarge},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := Open(tc.data, tc.limits); !errors.Is(err, tc.want) {
				t.Errorf("error = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestRelationshipsAndContentTypes(t *testing.T) {
	p := open(t, build(t,
		file{ContentTypesName, `<Types><Default Extension="PNG" ContentType="image/png"/><Override PartName="/word/document.xml" ContentType="type/doc"/></Types>`},
		file{"word/_rels/document.xml.rels", `<Relationships><Relationship Id="r1" Type="img" Target="media/a.png"/><Relationship Id="r2" Type="link" Target="https://example.com" TargetMode="External"/></Relationships>`},
	))

	for name, want := range map[string]string{"word/document.xml": "type/doc", "word/media/a.png": "image/png", "x.zzz": ""} {
		if got, err := p.ContentType(name); err != nil || got != want {
			t.Errorf("ContentType(%s) = %q, %v", name, got, err)
		}
	}

	rels, err := p.Relationships("word/document.xml")
	if err != nil || len(rels) != 2 {
		t.Fatalf("rels = %v, %v", rels, err)
	}
	if got := ResolveTarget("word/document.xml", rels[0]); got != "word/media/a.png" {
		t.Errorf("target = %q", got)
	}
	if !rels[1].External || ResolveTarget("word/document.xml", rels[1]) != "" {
		t.Errorf("external = %+v", rels[1])
	}
	if got := ResolveTarget("word/document.xml", Relationship{Target: "../../outside"}); got != "" {
		t.Errorf("escape from the package = %q", got)
	}
}

// The fuzzer checks that no odd file crashes the opening.
func FuzzOpen(f *testing.F) {
	f.Add(build(f, file{"a.xml", "<a/>"}, file{"mimetype", "x"}))
	f.Fuzz(func(t *testing.T, data []byte) {
		p, err := Open(data, Limits{MaxPartSize: 1 << 20, MaxTotalSize: 4 << 20})
		if err != nil {
			return
		}
		for _, name := range p.Names() {
			p.Read(name)
		}
		p.Write(&bytes.Buffer{})
	})
}
