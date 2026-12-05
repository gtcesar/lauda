package lauda_test

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/docx"
	"github.com/gtcesar/lauda/odt"
)

// formats runs a test once for each format, through the common interface.
func formats(t *testing.T, test func(t *testing.T, doc lauda.Editor, reopen func() lauda.Editor)) {
	t.Helper()
	for name, build := range map[string]struct {
		create func() (lauda.Editor, error)
		open   func([]byte) (lauda.Editor, error)
	}{
		"docx": {
			func() (lauda.Editor, error) { return docx.New() },
			func(b []byte) (lauda.Editor, error) { return docx.OpenBytes(b) },
		},
		"odt": {
			func() (lauda.Editor, error) { return odt.New() },
			func(b []byte) (lauda.Editor, error) { return odt.OpenBytes(b) },
		},
	} {
		t.Run(name, func(t *testing.T) {
			doc, err := build.create()
			if err != nil {
				t.Fatal(err)
			}
			test(t, doc, func() lauda.Editor {
				var b bytes.Buffer
				if err := doc.Save(&b); err != nil {
					t.Fatal(err)
				}
				again, err := build.open(b.Bytes())
				if err != nil {
					t.Fatal(err)
				}
				return again
			})
		})
	}
}

func bodyOf(t *testing.T, doc lauda.Editor) lauda.Container {
	t.Helper()
	body, err := doc.Body()
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func TestBothFormatsReadWhatTheyWrite(t *testing.T) {
	formats(t, func(t *testing.T, doc lauda.Editor, reopen func() lauda.Editor) {
		body := bodyOf(t, doc)
		body.AddHeading(1, "Título")
		body.AddParagraph(lauda.ParagraphStyle{Align: lauda.AlignCenter}).
			AddText("Cliente:  ").AddText(" Acme\nLtda\t.", lauda.TextStyle{Bold: true})
		list := body.AddList(lauda.ListStyle{Kind: lauda.Numbers})
		list.AddItem().AddText("um")
		list.AddItem(2).AddText("fundo")
		row := body.AddTable(lauda.TableStyle{Width: lauda.Cm(10), Borders: true}).AddRow(lauda.RowStyle{Header: true})
		row.AddCell(lauda.Cm(5)).AddText("A")
		row.AddCell(lauda.Cm(5)).AddText("B")

		want := "Título\nCliente:   Acme\nLtda\t.\num\nfundo\nA\nB"
		if got := text(t, reopen()); got != want {
			t.Errorf("texto = %q", got)
		}
	})
}

func TestBothFormatsFillWhatTheyCreate(t *testing.T) {
	formats(t, func(t *testing.T, doc lauda.Editor, reopen func() lauda.Editor) {
		body := bodyOf(t, doc)
		body.AddText("Olá ${nome}, veja ${foto} aqui")
		body.AddText("${bloco}")
		section, err := doc.Section()
		if err != nil {
			t.Fatal(err)
		}
		header, err := section.Header()
		if err != nil {
			t.Fatal(err)
		}
		header.AddText("${nome} ${foto}")
		footer, err := section.Footer()
		if err != nil {
			t.Fatal(err)
		}
		footer.AddParagraph().AddText("Página ").AddPageNumber().AddText(" de ").AddPageCount()

		again := reopen()
		if n, err := again.SetImage("foto", pngOf(t, 10, 10)); err != nil || n != 2 {
			t.Fatalf("imagens = %d (%v)", n, err)
		}
		if n := fill(t, again, map[string]string{"nome": "Ana"}); n != 2 {
			t.Errorf("preenchidas = %d", n)
		}
		n, err := again.SetBlock("bloco", func(c lauda.Container) {
			c.AddTable().AddRow().AddCell(lauda.Cm(4)).AddImage(jpegOf(t, 8, 8))
			c.AddText("depois")
		})
		if err != nil || n != 1 {
			t.Fatalf("blocos = %d (%v)", n, err)
		}
		got := text(t, again)
		for _, want := range []string{"Olá Ana, veja  aqui", "depois", "Ana ", "Página 1 de 1"} {
			if !strings.Contains(got, want) {
				t.Errorf("falta %q em %q", want, got)
			}
		}
		if strings.Contains(got, "$") {
			t.Errorf("sobrou marca: %q", got)
		}
		if err := again.Save(io.Discard); err != nil {
			t.Fatal(err)
		}
	})
}

func TestBothFormatsSectionsAndStyles(t *testing.T) {
	formats(t, func(t *testing.T, doc lauda.Editor, reopen func() lauda.Editor) {
		if err := doc.DefineStyle(lauda.NamedStyle{Name: "Meu estilo", Text: lauda.TextStyle{Italic: true}}); err != nil {
			t.Fatal(err)
		}
		if err := doc.SetDefaultText(lauda.TextStyle{Font: "Arial", Size: 10}); err != nil {
			t.Fatal(err)
		}
		body := bodyOf(t, doc)
		body.AddParagraph(lauda.ParagraphStyle{Style: "meu estilo"}).AddText("um")
		first, err := doc.Section()
		if err != nil {
			t.Fatal(err)
		}
		first.SetPage(lauda.PageStyle{Size: lauda.A5, FirstNumber: 3})
		if _, err := doc.AddSection(lauda.PageStyle{Orientation: lauda.Landscape}); err != nil {
			t.Fatal(err)
		}
		body.AddText("dois")
		if _, err := doc.AddSection(); err != nil {
			t.Fatal(err)
		}
		body.AddTable().AddRow().AddCell(lauda.Cm(3)).AddText("três")

		again := reopen()
		all, err := again.Sections()
		if err != nil || len(all) != 3 {
			t.Fatalf("seções = %d (%v)", len(all), err)
		}
		if got := text(t, again); strings.Contains(got, "um\n\ndois") {
			t.Errorf("parágrafo vazio sobrando: %q", got)
		}
		styles, err := again.Styles()
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, s := range styles {
			found = found || s.Name == "Meu estilo"
		}
		if !found {
			t.Errorf("estilos = %v", styles)
		}
	})
}

func TestBothFormatsReportErrorsOnSave(t *testing.T) {
	for _, c := range []struct {
		want error
		do   func(lauda.Container)
	}{
		{lauda.ErrInvalidStyle, func(b lauda.Container) { b.AddText("x", lauda.TextStyle{Color: "azul"}) }},
		{lauda.ErrUnknownStyle, func(b lauda.Container) { b.AddParagraph(lauda.ParagraphStyle{Style: "nada"}) }},
		{lauda.ErrInvalidImage, func(b lauda.Container) { b.AddImage([]byte("x")) }},
	} {
		formats(t, func(t *testing.T, doc lauda.Editor, _ func() lauda.Editor) {
			c.do(bodyOf(t, doc))
			if err := doc.Save(io.Discard); !errors.Is(err, c.want) {
				t.Errorf("Save = %v, quero %v", err, c.want)
			}
		})
	}
}

func TestOdtAddsToTheTemplatesOfTheEditors(t *testing.T) {
	for _, name := range []string{"testdata/minimo.odt", "testdata/libreoffice.odt", "testdata/template.odt"} {
		doc, err := odt.Open(name)
		if err != nil {
			t.Fatal(err)
		}
		body := bodyOf(t, doc)
		body.AddHeading(1, "acrescentado")
		section, err := doc.Section()
		if err != nil {
			t.Fatal(name, err)
		}
		header, err := section.Header()
		if err != nil {
			t.Fatal(name, err)
		}
		header.AddText("no cabeçalho")
		got := text(t, doc)
		if !strings.Contains(got, "acrescentado") || !strings.Contains(got, "no cabeçalho") {
			t.Errorf("%s: %q", name, got)
		}
		if err := doc.Save(io.Discard); err != nil {
			t.Fatal(name, err)
		}
	}
}

func TestOdtNewSectionDoesNotRepeatTheFirstPage(t *testing.T) {
	doc, err := odt.New()
	if err != nil {
		t.Fatal(err)
	}
	first, err := doc.Section()
	if err != nil {
		t.Fatal(err)
	}
	cover, err := first.Header(lauda.FirstPage)
	if err != nil {
		t.Fatal(err)
	}
	cover.AddText("capa")
	if _, err := doc.AddSection(); err != nil {
		t.Fatal(err)
	}
	if got := part(t, doc, "styles.xml"); strings.Count(got, "<style:header-first>") != 1 {
		t.Error(got)
	}
}
