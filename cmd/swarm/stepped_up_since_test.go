package main

import (
	"os"
	"path/filepath"
	"testing"
)

// If _stepped-up-since exits other than 0 for an ok escalate line of the slug at or after the time, 1
// for one before it, a failed one, another slug's or an events.tsv it cannot read, or exitUsage with one
// line for other than two arguments, or prints or writes, a row goes red.
func TestSteppedUpSinceEntry(t *testing.T) {
	dir := t.TempDir()
	events := filepath.Join(dir, "events.tsv")
	lines := "2026-12-01T01:00:00Z\tescalate\ts1\tw:me\tok (stalled: sonnet -> opus) ~~ version=0.48.7\n" +
		"2026-12-01T02:00:00Z\tescalate\ts2\tw:me\tfailed: no rung ~~ note=ok\n"
	if err := os.WriteFile(events, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, events string
		args         []string
		code         int
	}{
		{"at the time", events, []string{"s1", "2026-12-01T01:00:00Z"}, 0},
		{"after the time", events, []string{"s1", "2026-12-01T00:00:00Z"}, 0},
		{"before the time", events, []string{"s1", "2026-12-01T01:00:01Z"}, 1},
		{"a failed escalate", events, []string{"s2", "2026-12-01T00:00:00Z"}, 1},
		{"another slug", events, []string{"s3", "2026-12-01T00:00:00Z"}, 1},
		{"no events.tsv", filepath.Join(dir, "none.tsv"), []string{"s1", "2026-12-01T00:00:00Z"}, 1},
		{"one argument", events, []string{"s1"}, exitUsage},
		{"three arguments", events, []string{"s1", "2026-12-01T00:00:00Z", "x"}, exitUsage},
	} {
		frame := []string{"PATH=/usr/bin", "SWARMDEV_HOME=" + dir, "SWARMDEV_PROJECT=" + dir, "SWARMDEV_BOARD=" + dir + "/docs",
			"SWARMDEV_DIE_FILE=", "SWARMDEV_FIELDS_FILE=", "SWARMDEV_EVENTS_LOG=" + c.events}
		got := runFixture(t, frame, "", append([]string{"_stepped-up-since"}, c.args...)...)
		if got.code != c.code || got.stdout != "" || (c.code == exitUsage) != (got.stderr != "") || len(got.writes) != 0 {
			t.Errorf("_stepped-up-since, %s: exit %d, stdout %q, stderr %q, writes %q; want exit %d", c.name, got.code, got.stdout, got.stderr, got.writes, c.code)
		}
	}
}
