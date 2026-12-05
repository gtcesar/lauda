package lauda

import "time"

// Properties describes the document itself, what editors show in its
// properties window.
type Properties struct {
	Title       string
	Subject     string
	Author      string
	Keywords    string // separated by commas
	Description string
	Created     time.Time
	Modified    time.Time
}
