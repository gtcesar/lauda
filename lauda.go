// Package lauda holds what .docx and .odt documents have in common: the
// interfaces, the options and the errors. To open a document use the package
// of its format, lauda/docx or lauda/odt.
//
// Version 0.1 opens and saves documents without changing their content.
package lauda

import (
	"errors"
	"io"

	"github.com/gtcesar/lauda/internal/pack"
	"github.com/gtcesar/lauda/internal/xmltree"
)

// Format is the file format of a document.
type Format string

const (
	DOCX Format = "docx" // Office Open XML (Word)
	ODT  Format = "odt"  // OpenDocument Text (LibreOffice)
)

// Document is what every open document can do, whatever its format.
// An interface in Go is satisfied automatically by any type with these methods.
type Document interface {
	// Format tells which format the document is in.
	Format() Format
	// Parts lists the files inside the package, in their original order.
	Parts() []string
	// Part returns a copy of the content of one of those files.
	Part(name string) ([]byte, error)
	// Save writes the document to any destination: file, HTTP response, buffer.
	Save(w io.Writer) error
	// SaveFile writes the document to a path.
	SaveFile(path string) error
}

// Limits protects the opening against files built to exhaust memory.
// A zero field means the default value.
type Limits = pack.Limits

// DefaultLimits returns the limits used when none is given.
func DefaultLimits() Limits { return pack.DefaultLimits() }

// Config is the result of applying the options. Format packages read it.
type Config struct {
	Limits Limits
}

// Option changes how a document is opened.
type Option func(*Config)

// WithLimits replaces the safety limits.
func WithLimits(limits Limits) Option {
	return func(c *Config) { c.Limits = limits }
}

// NewConfig starts from the defaults and applies each option in order.
func NewConfig(options ...Option) Config {
	config := Config{Limits: DefaultLimits()}
	for _, option := range options {
		option(&config)
	}
	return config
}

// Errors to be checked with errors.Is. The ones coming from the internal
// packages are repeated here so that users of the library can reach them.
var (
	// ErrWrongFormat: the package opens, but it is not the expected format.
	ErrWrongFormat = errors.New("lauda: document is not of the expected format")
	// ErrEncrypted: the content is protected by a password.
	ErrEncrypted = errors.New("lauda: document is password protected")

	ErrNotZip       = pack.ErrNotZip
	ErrTooLarge     = pack.ErrTooLarge
	ErrUnsafeName   = pack.ErrUnsafeName
	ErrPartNotFound = pack.ErrPartNotFound
	ErrMalformedXML = xmltree.ErrMalformed
	ErrDTD          = xmltree.ErrDTD
	ErrTooDeep      = xmltree.ErrTooDeep
)
