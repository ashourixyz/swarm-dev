package pyfmt

// This file gives the packages outside pyfmt the time rules time.go holds under unexported names.

// Datetime is a Python datetime as FromISO reads one: aware, or naive and read in time.Local.
type Datetime = timeDatetime

// FromISO is datetime.fromisoformat(s.replace("Z", "+00:00")) as python3 3.14 reads it; false
// where Python raises ValueError. timeFromISO's comment gives the forms it reads.
func FromISO(s string) (Datetime, bool) { return timeFromISO(s) }

// Timestamp is t.timestamp(): an aware time's instant, or a naive time's in time.Local. A naive
// time near years 1 and 9999 fails with Python's ValueError text.
func Timestamp(t Datetime) (float64, error) { return timeTimestamp(t) }
