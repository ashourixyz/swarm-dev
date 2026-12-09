package pyfmt

// This file gives the packages outside pyfmt the time rules time.go holds under unexported names.

import "time"

// Datetime is a Python datetime as FromISO reads one: aware, or naive and read in time.Local.
type Datetime = timeDatetime

// FromISO is datetime.fromisoformat(s.replace("Z", "+00:00")) as python3 3.14 reads it; false
// where Python raises ValueError. timeFromISO's comment gives the forms it reads.
func FromISO(s string) (Datetime, bool) { return timeFromISO(s) }

// Timestamp is t.timestamp(): an aware time's instant, or a naive time's in time.Local. A naive
// time near years 1 and 9999 fails with Python's ValueError text.
func Timestamp(t Datetime) (float64, error) { return timeTimestamp(t) }

// FromTimestamp is datetime.datetime.fromtimestamp(ts), a naive time in time.Local, failing with
// Python's text as timeFromTimestamp says.
func FromTimestamp(ts float64) (Datetime, error) { return timeFromTimestamp(ts) }

// Date is t.date().isoformat(): the day of t's own clock fields, with no zone change.
func Date(t Datetime) string { return t.wall.Format(time.DateOnly) }

// Repr is repr(s) of a str, as numRepr writes it.
func Repr(s string) string { return numRepr(s) }

// LocalDate is t.astimezone().date().isoformat(), the day in time.Local, failing as timeLocalDate
// says: with ErrDateRange where Python raises OverflowError, and with a ValueError's text otherwise.
func LocalDate(t Datetime) (string, error) { return timeLocalDate(t) }

// ErrDateRange is Python's OverflowError for an astimezone() that leaves years 1..9999. Every other
// error LocalDate gives is a ValueError.
const ErrDateRange = timeOutOfRange
