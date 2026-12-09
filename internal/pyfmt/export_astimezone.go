package pyfmt

import "time"

// Astimezone is t.astimezone(): t's instant in time.Local. It fails with Python's ValueError text
// where a naive time cannot be read in time.Local, and with ErrDateRange, Python's OverflowError,
// where the time in UTC or in time.Local leaves years 1..9999.
func Astimezone(t Datetime) (time.Time, error) { return timeAstimezone(t) }
