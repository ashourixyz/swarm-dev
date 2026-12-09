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

// Compare is Python's ordering of a and b, -1, 0 or 1. A naive and an aware time fail with the
// TypeError text Python raises when it compares or sorts such a pair.
func Compare(a, b Datetime) (int, error) { return timeCompare(a, b) }

// SubSeconds is (a - b).total_seconds(). A naive and an aware time fail with the TypeError text
// Python raises when it subtracts such a pair.
func SubSeconds(a, b Datetime) (float64, error) {
	us, err := timeSub(a, b)
	if err != nil {
		return 0, err
	}
	return timeTotalSeconds(us), nil
}

// LocalDate is t.astimezone().date().isoformat(): t's day in time.Local, failing with Python's
// text as timeLocalDate says.
func LocalDate(t Datetime) (string, error) { return timeLocalDate(t) }

// FromUTC is datetime.datetime.fromtimestamp(ts, datetime.timezone.utc) of t's instant: an aware
// time in UTC, rounded to the microsecond Python holds. clock.UTCNow's time becomes clock.py's
// utc_now() this way.
func FromUTC(t time.Time) Datetime {
	at := t.UTC().Round(time.Microsecond)
	return Datetime{at: at, wall: at, aware: true}
}

// ErrOutOfRange is the OverflowError astimezone() raises when the time in UTC or in time.Local
// leaves years 1..9999: LocalDate fails with it there. A section that catches only ValueError fails
// on it, where it skips LocalDate's other errors.
const ErrOutOfRange = timeOutOfRange
