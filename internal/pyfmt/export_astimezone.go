package pyfmt

import (
	"errors"
	"time"
)

// Astimezone is t.astimezone(): t's instant in time.Local. It fails with Python's ValueError text
// where a naive time cannot be read in time.Local, and with Python's OverflowError text, which
// IsOverflow reports, where the time in UTC or in time.Local leaves years 1..9999.
func Astimezone(t Datetime) (time.Time, error) { return timeAstimezone(t) }

// IsOverflow reports whether err is the OverflowError Astimezone and AddDays fail with, where
// Astimezone's other errors are Python ValueErrors.
func IsOverflow(err error) bool { return errors.Is(err, timeOutOfRange) }
