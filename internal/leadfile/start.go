package leadfile

import (
	"strings"
	"time"
)

// startLayouts are the forms ps's lstart takes: the month first (the C locale, and a job with no LANG),
// or the day first (en_GB).
var startLayouts = []string{"Mon Jan 2 15:04:05 2006", "Mon 2 Jan 15:04:05 2006"}

// StartTime is lstart's text as a time, in no zone of its own, and whether it could be parsed. ps prints
// a start in its caller's locale, so a row's start and ps's are one when their times are, whatever
// their texts.
func StartTime(s string) (time.Time, bool) {
	s = strings.Join(strings.Fields(s), " ")
	for _, layout := range startLayouts {
		if at, err := time.Parse(layout, s); err == nil {
			return at, true
		}
	}
	return time.Time{}, false
}
