package clock

import (
	"os"
	"strings"
	"time"
)

// tzVar names the local zone, for the C library and so for python3, and for Go's time package.
const tzVar = "TZ"

// fallbackZone is the name Go's time package gives time.Local when it could not load TZ, or the
// machine's zone, and fell back to UTC.
const fallbackZone = "UTC"

// UseTZRule sets time.Local to the zone TZRule reads from TZ, when Go's time package did not load
// TZ itself and fell back to UTC. The C library reads a POSIX TZ rule such as JST-9 or
// EST5EDT,M3.2.0,M11.1.0, so python3 does, while Go reads a rule only at the end of a zone file. So
// with it the Go takes the same local days as the Python under such a TZ. An unset or empty TZ, and
// one Go loaded, leave time.Local as it is.
func UseTZRule() {
	tz := os.Getenv(tzVar)
	if tz == "" || time.Local.String() != fallbackZone {
		return
	}
	if loc, ok := TZRule(tz); ok {
		time.Local = loc
	}
}

// TZRule is the zone the POSIX TZ rule tz names, which Go's own reading of a zone file's last line
// gives. A tz that is no rule reads as UTC, as the C library reads it. A tz that starts with a colon
// names a zone file and no rule, so it gives false.
func TZRule(tz string) (*time.Location, bool) {
	if tz == "" || strings.HasPrefix(tz, ":") {
		return nil, false
	}
	loc, err := time.LoadLocationFromTZData(tz, ruleOnlyTZif(tz))
	return loc, err == nil
}

// The parts of the TZif file ruleOnlyTZif makes (RFC 9636).
const (
	tzifMagic   = "TZif2" // the magic, then version 2, whose data ends with a rule
	tzifPadding = 15      // the header's unused bytes
	tzifAbbrev  = "UTC\x00"
)

// ruleOnlyTZif is a version 2 TZif file that holds rule and nothing else: no transitions, one zone
// type at UTC, which the time package takes only where rule does not parse. With no transition, the
// time package reads every instant through the rule.
func ruleOnlyTZif(rule string) []byte {
	block := func(b []byte) []byte {
		b = append(b, tzifMagic...)
		b = append(b, make([]byte, tzifPadding)...)
		// the counts: UT/local and standard/wall indicators, leap seconds, transitions, zone types and
		// abbreviation bytes
		for _, n := range []int{0, 0, 0, 0, 1, len(tzifAbbrev)} {
			b = appendUint32(b, n)
		}
		b = appendUint32(b, 0) // the zone type's offset from UTC
		b = append(b, 0, 0)    // not daylight saving time; its abbreviation at byte 0
		return append(b, tzifAbbrev...)
	}
	// The version 1 block comes first, and readers of version 2 skip it.
	return append(block(block(nil)), "\n"+rule+"\n"...)
}

// appendUint32 appends n to b as 4 bytes, big-endian, as TZif holds its numbers.
func appendUint32(b []byte, n int) []byte {
	return append(b, byte(n>>24), byte(n>>16), byte(n>>8), byte(n))
}
