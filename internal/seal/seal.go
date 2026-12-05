// Package seal keeps the interfaces of lauda implemented by lauda alone, so
// that they can gain methods without breaking anybody.
package seal

// Token is a type other modules cannot name, being in an internal package. An
// interface that asks for a method taking it cannot be implemented elsewhere.
type Token struct{}

// Seal gives that method to the types that embed it.
type Seal struct{}

// Sealed does nothing.
func (Seal) Sealed(Token) {}
