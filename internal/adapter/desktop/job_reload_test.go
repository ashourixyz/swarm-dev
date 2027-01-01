package desktop

import (
	"runtime"
	"slices"
	"testing"
)

// If Launchd named the other system's scheduler, or not this machine's for the zero Desktop, this goes red.
func TestLaunchd(t *testing.T) {
	for system, want := range map[string]bool{"darwin": true, "linux": false, "": runtime.GOOS == "darwin"} {
		if got := (Desktop{OS: system}).Launchd(); got != want {
			t.Errorf("Launchd() on %q is %t, want %t", system, got, want)
		}
	}
}

// If ReloadJobs started a program with SWARM_NOTIFY=off or on a Mac, ran another command, or took a failure
// for a success, a case goes red.
func TestReloadJobs(t *testing.T) {
	off := map[string]string{"SWARM_NOTIFY": "off"}
	reload := []string{"systemctl --user daemon-reload"}
	for _, c := range []struct {
		name, system, body, want string // want is the error's text; "" is none
		env                      map[string]string
		calls                    []string
	}{
		{"Linux", "linux", "", "", nil, reload},
		{"macOS", "darwin", "", "", nil, nil},
		{"a failure", "linux", "echo no >&2; exit 1", "systemctl daemon-reload: exit status 1: no", nil, reload},
		{"off on Linux", "linux", "", "the scheduler was not reloaded: SWARM_NOTIFY is off", off, nil},
		{"off on macOS", "darwin", "", "the scheduler was not reloaded: SWARM_NOTIFY is off", off, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := jobStubs(t, c.body)
			got := ""
			if err := shown(c.system, c.env).ReloadJobs(); err != nil {
				got = err.Error()
			}
			if got != c.want {
				t.Errorf("error %q, want %q", got, c.want)
			}
			if calls := jobCalls(t, dir); !slices.Equal(calls, c.calls) {
				t.Errorf("it started %q, want %q", calls, c.calls)
			}
		})
	}
}
