// Package config holds how a document is opened. Users of the library change it
// only through the options of package lauda.
package config

import "github.com/gtcesar/lauda/internal/pack"

// Config is the result of applying the options.
type Config struct {
	Limits pack.Limits
	// What goes before and after the name of a template mark.
	Opening, Closing string
}
