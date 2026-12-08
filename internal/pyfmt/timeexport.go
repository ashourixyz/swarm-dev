package pyfmt

// Datetime is a Python datetime, as FromISO reads one.
type Datetime = timeDatetime

// FromISO is datetime.fromisoformat(s.replace("Z", "+00:00")) as python3 3.14 reads it, false
// where Python raises ValueError. timeFromISO gives the rules.
func FromISO(s string) (Datetime, bool) { return timeFromISO(s) }

// Timestamp is t.timestamp(): an aware time's instant, or a naive time read in time.Local. A naive
// time fails with Python's ValueError text where its local year leaves 1..9999. timeTimestamp gives
// the rules.
func Timestamp(t Datetime) (float64, error) { return timeTimestamp(t) }
