package desktop

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

const jobTestLabel = "a.job"

// jobStubs puts a launchctl and a systemctl, which note their name and arguments in <dir>/calls and then
// run body, beside the two notification programs of stubs, and gives the folder. ${d} is the folder.
func jobStubs(t *testing.T, body string) string {
	t.Helper()
	dir := stubs(t, recorder)
	script := sh + "d=${0%/*}\n" + `echo "${0##*/} $*" >>"$d/calls"` + "\n" + body
	for _, name := range []string{jobMacProgram, jobLinuxProgram} {
		syscall.ForkLock.RLock()
		err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755)
		syscall.ForkLock.RUnlock()
		if err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// jobCalls is each call the stubs of dir noted, or nil when none ran.
func jobCalls(t *testing.T, dir string) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "calls"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
}

// If LoadJob asked less than Hidden, a case goes red.
func TestLoadJobStartsNothingWhenHidden(t *testing.T) {
	for _, c := range []struct {
		name string
		env  map[string]string
		want string
	}{
		{"off", map[string]string{"SWARM_NOTIFY": "off"}, "SWARM_NOTIFY is off"},
		{"over SSH", map[string]string{"SSH_TTY": "x"}, "over SSH"},
		{"from an agent", map[string]string{"SWARM_AGENT": "b"}, "an agent's session"},
	} {
		for _, system := range bothSystems {
			t.Run(c.name+" on "+system, func(t *testing.T) {
				dir := jobStubs(t, "exit 113")
				if err := shown(system, c.env).LoadJob("/x/" + jobTestLabel + ".plist"); err == nil || !strings.Contains(err.Error(), c.want) {
					t.Errorf("error %v, want %q in it", err, c.want)
				}
				if calls := jobCalls(t, dir); calls != nil {
					t.Errorf("it started %q, want nothing", calls)
				}
			})
		}
	}
}

// jobLoadedStub is a launchctl and a systemctl whose job is loaded while ${d}/loaded is there.
const jobLoadedStub = `case "$*" in
bootout*|*disable*) /bin/rm "$d/loaded";;
print*) [ -e "$d/loaded" ] || exit 113;;
*is-active*) for u in "$@"; do case $u in a.job.*) [ -e "$d/loaded" ] && echo active || echo inactive;; esac; done;;
*is-enabled*) [ -e "$d/loaded" ] && echo enabled || { echo disabled; exit 1; };;
esac
`

// jobLoadedOff gives a Desktop of system with SWARM_NOTIFY=off, whose stub scheduler holds the job, and the
// file that is there while it does.
func jobLoadedOff(t *testing.T, system string) (Desktop, string) {
	t.Helper()
	loaded := filepath.Join(jobStubs(t, jobLoadedStub), "loaded")
	if err := os.WriteFile(loaded, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	return shown(system, map[string]string{"SWARM_NOTIFY": "off"}), loaded
}

// If SWARM_NOTIFY=off stopped an unload, the job it does not reach could not be taken out: this goes red.
func TestUnloadJobWithNotifyOff(t *testing.T) {
	for _, system := range bothSystems {
		d, loaded := jobLoadedOff(t, system)
		if answer, err := d.UnloadJob(jobTestLabel); answer != iface.JobGone || err != nil {
			t.Errorf("unload on %s answered %d, %v; want JobGone and no error", system, answer, err)
		}
		if _, err := os.Lstat(loaded); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("the job is still loaded on %s: %v", system, err)
		}
	}
}

// If SWARM_NOTIFY=off stopped the question, this goes red.
func TestJobLoadedWithNotifyOff(t *testing.T) {
	for _, system := range bothSystems {
		d, _ := jobLoadedOff(t, system)
		if loaded, err := d.JobLoaded(jobTestLabel); !loaded || err != nil {
			t.Errorf("JobLoaded on %s = %t, %v; want true and no error", system, loaded, err)
		}
	}
}

// If a method ran another command, left --user out or named another unit, a case goes red.
func TestJobCommands(t *testing.T) {
	gui := "gui/" + strconv.Itoa(os.Getuid())
	// down is a scheduler that holds no job.
	const down = `case "$1 $2" in print*) exit 113;; *is-active) echo inactive; [ "$4" ] && echo inactive; exit 3;; *is-enabled) echo disabled; exit 1;; esac`
	for _, c := range []struct {
		name, system string
		call         func(Desktop) error
		want         []string
	}{
		{"load", "darwin", func(d Desktop) error { return d.LoadJob("/x y/a.job.plist") }, []string{"launchctl bootstrap " + gui + " /x y/a.job.plist"}},
		{"load", "linux", func(d Desktop) error { return d.LoadJob("/x y/a.job.timer") },
			[]string{"systemctl --user daemon-reload", "systemctl --user enable --now a.job.timer"}},
		{"unload", "darwin", func(d Desktop) error { _, err := d.UnloadJob(jobTestLabel); return err },
			[]string{"launchctl bootout " + gui + "/a.job", "launchctl print " + gui + "/a.job"}},
		{"unload", "linux", func(d Desktop) error { _, err := d.UnloadJob(jobTestLabel); return err },
			[]string{"systemctl --user disable --now a.job.timer", "systemctl --user stop a.job.timer a.job.service",
				"systemctl --user is-active a.job.timer a.job.service", "systemctl --user is-enabled a.job.timer"}},
		{"loaded", "darwin", func(d Desktop) error { _, err := d.JobLoaded(jobTestLabel); return err }, []string{"launchctl print " + gui + "/a.job"}},
		{"loaded", "linux", func(d Desktop) error { _, err := d.JobLoaded(jobTestLabel); return err }, []string{"systemctl --user is-active a.job.timer"}},
	} {
		t.Run(c.name+" on "+c.system, func(t *testing.T) {
			dir := jobStubs(t, down)
			if err := c.call(shown(c.system, nil)); err != nil {
				t.Error(err)
			}
			if got := jobCalls(t, dir); !slices.Equal(got, c.want) {
				t.Errorf("it started\n %q\nwant\n %q", got, c.want)
			}
		})
	}
}

// jobSystemd is a systemctl that keeps its state in files of ${d}: enabled, timer and service are there
// while each holds, and a stopped service ends at the third is-active after its stop.
const jobSystemd = `shift; verb=$1; shift
case $verb in
disable) /bin/rm -f "$d/enabled" "$d/timer";;
stop) for u in "$@"; do case $u in *.timer) /bin/rm -f "$d/timer";; *.service) [ -e "$d/service" ] && echo >"$d/stopping";; esac; done;;
is-active)
	if [ -e "$d/stopping3" ]; then /bin/rm -f "$d/service" "$d/stopping"*
	elif [ -e "$d/stopping2" ]; then echo >"$d/stopping3"
	elif [ -e "$d/stopping" ]; then echo >"$d/stopping2"; fi
	code=3
	for u in "$@"; do
		if [ -e "$d/${u##*.}" ]; then code=0; [ -e "$d/stopping" ] && echo deactivating || echo active; else echo inactive; fi
	done
	exit $code;;
is-enabled) if [ -e "$d/enabled" ]; then echo enabled; else echo disabled; exit 1; fi;;
esac
exit 0
`

// If UnloadJob stopped the timer alone, or answered before the run under way had ended, this goes red.
func TestUnloadJobEndsARunUnderWay(t *testing.T) {
	dir := jobStubs(t, jobSystemd)
	parts := []string{"enabled", "timer", "service"}
	for _, part := range parts {
		if err := os.WriteFile(filepath.Join(dir, part), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	answer, err := shown("linux", nil).jobUnload(jobTestLabel, time.Millisecond, 20*time.Second)
	if answer != iface.JobGone || err != nil {
		t.Errorf("unload answered %d, %v; want JobGone and no error", answer, err)
	}
	for _, part := range parts {
		if _, err := os.Lstat(filepath.Join(dir, part)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("the %s is still there once unload returned: %v", part, err)
		}
	}
}

// If an unload took a scheduler that gave no answer, or a job still there, for one that had gone, or
// stopped asking at the first yes, a case goes red. JobLoaded is asked in the same state.
func TestUnloadJobAnswers(t *testing.T) {
	const second = `n=$d/asked; [ -e "$n" ] && `
	const down = `case $2 in is-active) echo inactive; [ "$4" ] && echo inactive; exit 3;; esac; `
	for _, c := range []struct {
		name, system, body string
		want               iface.JobAnswer
		why                string // in the error; "" is no error
		loaded             bool   // JobLoaded's answer, where it has one
		unasked            bool   // JobLoaded has none
	}{
		{name: "not loaded", system: "darwin", body: `echo none >&2; [ $1 = print ] && exit 113; exit 3`, want: iface.JobGone},
		{name: "gone at the second ask", system: "darwin", body: `[ $1 = print ] || exit 36; ` + second + `exit 113; echo >"$n"`, want: iface.JobGone},
		{name: "still loaded", system: "darwin", body: `[ $1 = print ] || { echo busy >&2; exit 36; }`, want: iface.JobStill, why: "bootout: exit status 36: busy", loaded: true},
		{name: "no desktop session", system: "darwin", body: `echo no domain >&2; exit 125`, want: iface.JobUnasked, why: "print: exit status 125: no domain", unasked: true},
		{name: "a hang", system: "darwin", body: `exec /bin/sleep 30`, want: iface.JobUnasked, why: "did not end within", unasked: true},
		{name: "no units", system: "linux", body: down + `echo not-found; exit 4`, want: iface.JobGone},
		{name: "no units in an older systemd", system: "linux", body: down + `[ "$LC_ALL" = C ] && echo "Failed to get unit file state for $3: No such file or directory" >&2; exit 1`, want: iface.JobGone},
		{name: "an unread unit file", system: "linux", body: down + `echo "Failed to get unit file state for $3: Access denied" >&2; exit 1`, want: iface.JobUnasked, why: "is-enabled: exit status 1: Failed to get unit file state for a.job.timer: Access denied"},
		{name: "no bus at the last ask", system: "linux", body: down + `echo "Failed to connect to bus: No such file or directory" >&2; exit 1`, want: iface.JobUnasked, why: "did not say whether a.job.timer is enabled"},
		{name: "a read that was killed", system: "linux", body: down + `echo disabled; kill -KILL $$`, want: iface.JobUnasked, why: "did not say whether a.job.timer is enabled"},
		{name: "a state it does not know", system: "linux", body: down + `echo bad; exit 1`, want: iface.JobUnasked, why: "did not say whether a.job.timer is enabled"},
		{name: "a run that failed", system: "linux", body: `case $2 in is-active) echo inactive; [ "$4" ] && echo failed; exit 3;; esac; echo disabled; exit 1`, want: iface.JobGone},
		{name: "a service that runs on", system: "linux", body: `[ $2 = is-active ] && { echo inactive; [ "$4" ] && echo activating; exit 3; }`, want: iface.JobStill, why: "still loaded"},
		{name: "a timer still enabled", system: "linux", body: `case $2 in disable) echo read-only >&2; exit 1;; is-active) echo inactive; [ "$4" ] && echo inactive; exit 3;; is-enabled) echo enabled;; esac`,
			want: iface.JobStill, why: "disable: exit status 1: read-only"},
		{name: "no bus", system: "linux", body: `echo no bus >&2; exit 1`, want: iface.JobUnasked, why: "is-active: exit status 1: no bus", unasked: true},
		{name: "a hang", system: "linux", body: `exec /bin/sleep 30`, want: iface.JobUnasked, why: "did not end within", unasked: true},
	} {
		t.Run(c.name+" on "+c.system, func(t *testing.T) {
			jobStubs(t, c.body)
			d := shown(c.system, nil)
			if c.name == "a hang" {
				d.Bound = 300 * time.Millisecond
			}
			answer, err := d.jobUnload(jobTestLabel, time.Millisecond, 200*time.Millisecond)
			if c.name == "gone at the second ask" {
				answer, err = d.jobUnload(jobTestLabel, time.Millisecond, time.Minute)
			}
			if answer != c.want || (err == nil) != (c.why == "") || err != nil && !strings.Contains(err.Error(), c.why) {
				t.Errorf("unload answered %d, %v; want %d and %q", answer, err, c.want, c.why)
			}
			if loaded, err := d.JobLoaded(jobTestLabel); loaded != c.loaded || (err != nil) != c.unasked {
				t.Errorf("JobLoaded = %t, %v; want %t, and an error: %t", loaded, err, c.loaded, c.unasked)
			}
		})
	}
}

// If LoadJob went on past a daemon-reload that failed, or took a failure for a success, a case goes red.
func TestLoadJobFails(t *testing.T) {
	for _, c := range []struct {
		system, want string
	}{{"darwin", "launchctl bootstrap: exit status 1: no"}, {"linux", "systemctl daemon-reload: exit status 1: no"}} {
		dir := jobStubs(t, "echo no >&2; exit 1")
		if err := shown(c.system, nil).LoadJob("/x/a.job.timer"); err == nil || err.Error() != c.want {
			t.Errorf("LoadJob on %s: %v, want %q", c.system, err, c.want)
		}
		if calls := jobCalls(t, dir); len(calls) != 1 {
			t.Errorf("LoadJob on %s started %q, want one call", c.system, calls)
		}
	}
}
