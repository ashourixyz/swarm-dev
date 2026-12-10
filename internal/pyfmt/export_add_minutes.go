package pyfmt

import (
	"fmt"
	"time"
)

// timeDayMinutes is the minutes in a day, and timeMaxDeltaDays the days a timedelta may hold either
// side of zero.
const (
	timeDayMinutes   = 24 * 60
	timeMaxDeltaDays = 999999999
)

// DeltaMinutes is the OverflowError datetime.timedelta(minutes=minutes) raises, with Python's text,
// or nil when the timedelta holds that many minutes.
func DeltaMinutes(minutes int) error {
	if days := timeFloorDays(minutes); days > timeMaxDeltaDays || days < -timeMaxDeltaDays {
		return fmt.Errorf("days=%d; must have magnitude <= %d", days, timeMaxDeltaDays)
	}
	return nil
}

// AddMinutes is d + datetime.timedelta(minutes=minutes): the clock fields move by that many
// minutes, so no DST change moves the clock, an aware time keeps its offset, and a naive time's fold
// is 0 again. It fails as DeltaMinutes does, and with Python's OverflowError text for a result
// outside years 1..9999.
func AddMinutes(d Datetime, minutes int) (Datetime, error) {
	if err := DeltaMinutes(minutes); err != nil {
		return Datetime{}, err
	}
	days := timeFloorDays(minutes)
	rest := time.Duration(minutes-days*timeDayMinutes) * time.Minute
	wall := d.wall.AddDate(0, 0, days).Add(rest)
	if y := wall.Year(); y < timeMinYear || y > timeMaxYear {
		return Datetime{}, timeOutOfRange
	}
	if !d.aware {
		return Datetime{wall: wall}, nil
	}
	return Datetime{at: wall.Add(-d.offset), wall: wall, offset: d.offset, aware: true}, nil
}

// timeFloorDays is minutes // 1440, rounded down as Python's floor division is.
func timeFloorDays(minutes int) int {
	days := minutes / timeDayMinutes
	if minutes%timeDayMinutes < 0 {
		days--
	}
	return days
}
