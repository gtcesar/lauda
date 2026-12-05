package document

import (
	"github.com/gtcesar/lauda/internal/seal"
	"io"

	"github.com/gtcesar/lauda"
)

// Public is the part of Base that users of the library see. Each format embeds
// this interface and keeps the Base itself in a private field: the methods
// listed here are promoted to its Document, and the internal ones are not.
type Public interface {
	Sealed(seal.Token)
	Err() error
	Format() lauda.Format
	Parts() []string
	Part(name string) ([]byte, error)
	Text() (string, error)
	Variables() ([]string, error)
	SetValue(name, value string) (int, error)
	SetValues(values map[string]string) (int, error)
	Save(w io.Writer) error
	SaveFile(path string) error
}

// This line makes the compiler check that Base provides all of it.
var _ Public = (*Base)(nil)
