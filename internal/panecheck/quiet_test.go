package panecheck

import (
	"testing"
	"time"
)

// If Quiet answered otherwise than pane_quiet did over testdata/quiet_steps.tsv (a second under
// stall_minutes, at it, a minute over it, then with a test run, a background task and an empty read), a
// case would no longer give the recorder's line, and this goes red.
func TestQuietIsPaneQuiet(t *testing.T) {
	steps, want := checkRows(t, "quiet_steps.tsv", 5), checkRows(t, "quiet_expected.tsv", 2)
	if len(steps) != len(want) {
		t.Fatalf("quiet_steps.tsv has %d cases and quiet_expected.tsv %d rows; change both by hand", len(steps), len(want))
	}
	for i, s := range steps {
		now := checkTime(t, s[2])
		d := QuietDeps{
			Now:          func() time.Time { return time.Unix(now, 0) },
			StallMinutes: 30,
			Background:   func(name string) bool { return name == "story-a" && s[3] == "1" },
			Testing:      func(target string) bool { return target == checkPane && s[4] == "1" },
		}
		line, quiet := d.Quiet("story-a", checkPane, checkTime(t, s[1]))
		if line != checkOr(want[i][1]) || quiet != (line != "") {
			t.Errorf("%s: Quiet = %q, %v; pane_quiet gave %q", s[0], line, quiet, want[i][1])
		}
	}
}
