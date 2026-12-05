package document

import "time"

// DateLayout is how both formats write the date of a comment: local time.
const DateLayout = "2006-01-02T15:04:05"

// Date reads the date of a comment or change; zero if missing or unreadable.
func Date(value string) time.Time {
	if date, err := time.Parse(time.RFC3339, value); err == nil {
		return date
	}
	// Without a zone the date is local time, as written here and by the editors.
	if date, err := time.ParseInLocation(DateLayout, value, time.Local); err == nil {
		return date
	}
	return time.Time{}
}
