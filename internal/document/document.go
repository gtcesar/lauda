// Package document has the behaviour .docx and .odt share. Each format embeds
// Base in its own type and receives these methods: it is how Go does what a
// trait would do in other languages.
package document

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/gtcesar/lauda"
	"github.com/gtcesar/lauda/internal/pack"
)

// Base is the common part of an open document.
type Base struct {
	Package *pack.Package
	format  lauda.Format
	dialect Dialect
}

// ReadFile loads a file, refusing it before reading if it is over the limit.
func ReadFile(path string, config lauda.Config) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	return ReadAt(file, info.Size(), config)
}

// ReadAt loads size bytes from any random access source.
func ReadAt(r io.ReaderAt, size int64, config lauda.Config) ([]byte, error) {
	limit := config.Limits.MaxPackageSize
	if limit <= 0 {
		limit = lauda.DefaultLimits().MaxPackageSize
	}
	if size < 0 || size > limit {
		return nil, fmt.Errorf("%w: file of %d bytes", lauda.ErrTooLarge, size)
	}
	data := make([]byte, size)
	if _, err := io.ReadFull(io.NewSectionReader(r, 0, size), data); err != nil {
		return nil, fmt.Errorf("read document: %w", err)
	}
	return data, nil
}

// Use tells Base how to read the XML of the format.
func (b *Base) Use(dialect Dialect) { b.dialect = dialect }

// New opens the package. The format package checks its content afterwards.
func New(data []byte, format lauda.Format, config lauda.Config) (Base, error) {
	p, err := pack.Open(data, config.Limits)
	if err != nil {
		return Base{}, err
	}
	return Base{Package: p, format: format}, nil
}

// Format tells which format the document is in.
func (b *Base) Format() lauda.Format { return b.format }

// Parts lists the files inside the package.
func (b *Base) Parts() []string { return b.Package.Names() }

// Part returns a copy of the content of one file of the package.
func (b *Base) Part(name string) ([]byte, error) { return b.Package.Read(name) }

// Save writes the whole package.
func (b *Base) Save(w io.Writer) error { return b.Package.Write(w) }

// SaveFile writes to a temporary file in the same folder and then renames it,
// so a failure never leaves a half written document over the previous one.
func (b *Base) SaveFile(path string) (err error) {
	temp, err := os.CreateTemp(filepath.Dir(path), ".lauda-*")
	if err != nil {
		return err
	}
	// A defer runs when the function returns; here it cleans up after an error.
	defer func() {
		if err != nil {
			temp.Close()
			os.Remove(temp.Name())
		}
	}()
	if err = b.Save(temp); err != nil {
		return err
	}
	// CreateTemp makes the file readable only by its owner.
	if err = temp.Chmod(0o644); err != nil {
		return err
	}
	if err = temp.Close(); err != nil {
		return err
	}
	return os.Rename(temp.Name(), path)
}
