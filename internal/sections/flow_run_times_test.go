package sections

import (
	"bytes"
	"testing"
	"testing/fstest"
)

// A row whose time astimezone() cannot move into years 1..9999 raised OverflowError in the Python,
// which its except ValueError did not catch, so the section failed. If the Go skips that row instead,
// or fails with other text, this goes red. A time that does not parse is a ValueError, and only skips.
// A torn last line (no newline: its writer had not finished it) is skipped too; if it counts, this goes red.
func TestFlowRunTimesSkipsAndFails(t *testing.T) {
	args := make([]string, len(FlowKeys))
	args[0], args[1], args[4] = "0000-00-00", "9999-12-30", "/p/.swarm/events.tsv"
	for _, c := range []struct {
		name, row, want string
		code            int
	}{
		{"out of range", "0001-01-01T00:00:00+01:00\tnext\t1.000\t1.00\n", "error: run_times: date value out of range\n", ExitReported},
		{"no time", "yesterday\tnext\t1.000\t1.00\n", "no run times logged in the window (0000-00-00 to 9999-12-30)\n", 0},
		{"torn", "2026-10-02T09:00:00Z\tnext\t1.000\t1.00", "no run times logged in the window (0000-00-00 to 9999-12-30)\n", 0},
	} {
		store := eventsStore{fsys: fstest.MapFS{"p/.swarm/run-times.tsv": &fstest.MapFile{Data: []byte(c.row)}}}
		var out, errOut bytes.Buffer
		code := flowRunTimes(Input{Name: flowRunTimesName, Args: args, Getenv: func(string) string { return "" },
			Store: store, Stdout: &out, Stderr: &errOut})
		if code != c.code || out.String() != c.want {
			t.Errorf("%s: exit %d, stdout %q; want exit %d, stdout %q", c.name, code, out.String(), c.code, c.want)
		}
	}
}
