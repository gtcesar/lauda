package document

import "time"

// DateLayout is how both formats write the date of a comment: local time.
const DateLayout = "2006-01-02T15:04:05"

// Date reads the date of a comment or change; zero if missing or unreadable.
func Date(value string) time.Time {
	for _, layout := range []string{time.RFC3339, DateLayout} {
		if date, err := time.Parse(layout, value); err == nil {
			return date
		}
	}
	return time.Time{}
}
