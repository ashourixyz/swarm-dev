package desktop

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

// bothSystems are the systems each test stands in for, whatever machine it runs on.
var bothSystems = []string{"darwin", "linux"}

// sh starts a stub that /bin/sh runs.
const sh = "#!/bin/sh\n"

// stubs puts an osascript and a notify-send, each holding script, in a new folder, makes that folder
// the whole of PATH, so the real ones are never found, and gives the folder. The write holds
// syscall.ForkLock, so no child holds a stub open when it is run.
func stubs(t *testing.T, script string) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{macProgram, linuxProgram} {
		syscall.ForkLock.RLock()
		err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755)
		syscall.ForkLock.RUnlock()
		if err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)
	return dir
}

// recorder is a stub's script that writes its name and each of its arguments to <dir>/args, each
// ended by a NUL.
const recorder = sh + `for a in "${0##*/}" "$@"; do printf '%s\0' "$a"; done >"${0%/*}/args"`

// recorded is what a recorder in dir wrote, or nil when no stub ran.
func recorded(t *testing.T, dir string) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "args"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(b), "\x00"), "\x00")
}

// shown is a Desktop of system with a session of this user's and nothing that hides it, with env over
// that.
func shown(system string, env map[string]string) Desktop {
	return Desktop{
		OS: system,
		Getenv: func(name string) string {
			if v, ok := env[name]; ok {
				return v
			}
			return map[string]string{"DISPLAY": ":0"}[name]
		},
		ConsoleOwner: func() (int, error) { return os.Getuid(), nil },
	}
}

// If Notify put the text in the script or in a shell's words, dropped the --, swapped the text and the
// title, or left out one of notify-send's escapes, this goes red.
func TestNotifyPassesTheTextAsOneArgument(t *testing.T) {
	const title = `-t "1" & <b>`
	const text = "-e \"it's\" \\n $(touch x) `id` & <i>two</i>\nlines"
	for _, c := range []struct {
		system string
		want   []string
	}{
		{"darwin", []string{"osascript", "-e", notifyScript, "--", text, title}},
		{"linux", []string{"notify-send", "--", title, "-e \"it's\" \\\\n $(touch x) `id` &amp; &lt;i&gt;two&lt;/i&gt;\nlines"}},
	} {
		t.Run(c.system, func(t *testing.T) {
			dir := stubs(t, recorder)
			if err := shown(c.system, nil).Notify(title, text); err != nil {
				t.Fatal(err)
			}
			if got := recorded(t, dir); !slices.Equal(got, c.want) {
				t.Errorf("the stub's name and arguments:\n got %q\nwant %q", got, c.want)
			}
		})
	}
}

// If Hidden dropped a reason or read them in another order, or Notify did not ask it, a case goes red.
func TestHidden(t *testing.T) {
	everything := map[string]string{"SWARM_NOTIFY": "off", "SWARM_AGENT": "b", "SSH_TTY": "/dev/pts/1"}
	for _, c := range []struct {
		name    string
		systems []string
		env     map[string]string
		noPath  bool                // PATH holds neither program
		owner   func() (int, error) // nil: this user owns the console
		want    string              // in the reason; "" is not hidden
	}{
		{name: "nothing hides it", systems: bothSystems},
		{name: "another SWARM_NOTIFY", systems: bothSystems, env: map[string]string{"SWARM_NOTIFY": "on"}},
		{name: "off", systems: bothSystems, env: map[string]string{"SWARM_NOTIFY": "off"}, want: "SWARM_NOTIFY is off"},
		{name: "off is first", systems: bothSystems, env: everything, noPath: true, want: "SWARM_NOTIFY is off"},
		{name: "a Claude agent", systems: bothSystems, env: map[string]string{"SWARM_AGENT": "b"}, want: "an agent's session (SWARM_AGENT"},
		{name: "an agent before SSH", systems: bothSystems, env: map[string]string{"SWARM_AGENT": "b", "SSH_TTY": "x"}, want: "an agent's session"},
		{name: "any agent", systems: bothSystems, env: map[string]string{"SWARM_GH_CALLER": "b"}, want: "an agent's session (SWARM_GH_CALLER"},
		{name: "codex's sandbox", systems: bothSystems, env: map[string]string{"CODEX_SANDBOX": "seatbelt"}, want: "codex's sandbox"},
		{name: "SSH_CONNECTION", systems: bothSystems, env: map[string]string{"SSH_CONNECTION": "::1 1 ::1 22"}, want: "over SSH (SSH_CONNECTION"},
		{name: "SSH_TTY", systems: bothSystems, env: map[string]string{"SSH_TTY": "/dev/pts/1"}, want: "over SSH (SSH_TTY"},
		{name: "SSH before the program", systems: bothSystems, env: map[string]string{"SSH_TTY": "x"}, noPath: true, want: "over SSH"},
		{name: "no osascript", systems: []string{"darwin"}, noPath: true, want: "no osascript on PATH"},
		{name: "no notify-send", systems: []string{"linux"}, noPath: true, want: "no notify-send on PATH"},
		{name: "another user's console", systems: []string{"darwin"}, want: "another user owns /dev/console",
			owner: func() (int, error) { return os.Getuid() + 1, nil }},
		{name: "an unread console", systems: []string{"darwin"}, want: "could not be read: no stat",
			owner: func() (int, error) { return 0, errors.New("no stat") }},
		{name: "no display", systems: []string{"linux"}, env: map[string]string{"DISPLAY": ""}, want: "neither DISPLAY nor WAYLAND_DISPLAY"},
		{name: "Wayland alone", systems: []string{"linux"}, env: map[string]string{"DISPLAY": "", "WAYLAND_DISPLAY": "wayland-0"}},
		{name: "a Mac has no DISPLAY", systems: []string{"darwin"}, env: map[string]string{"DISPLAY": ""}},
		{name: "a console on Linux", systems: []string{"linux"}, owner: func() (int, error) { return os.Getuid() + 1, nil }},
	} {
		for _, system := range c.systems {
			t.Run(c.name+" on "+system, func(t *testing.T) {
				dir := stubs(t, recorder)
				if c.noPath {
					t.Setenv("PATH", t.TempDir())
				}
				d := shown(system, c.env)
				if c.owner != nil {
					d.ConsoleOwner = c.owner
				}
				why := d.Hidden()
				if (why == "") != (c.want == "") || !strings.Contains(why, c.want) {
					t.Errorf("Hidden() = %q, want %q in it", why, c.want)
				}
				err := d.Notify("title", "text")
				ran := recorded(t, dir) != nil
				if c.want == "" && (err != nil || !ran) {
					t.Errorf("Notify: %v, and a stub ran: %t; want no error and a start", err, ran)
				}
				if c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want) || ran) {
					t.Errorf("Notify: %v, and a stub ran: %t; want the reason %q and no start", err, ran, c.want)
				}
			})
		}
	}
}

// If Notify lost its deadline, waited on a pipe past it, or took a failure for a success, a case goes
// red. Only a hang gets a short deadline, as a loaded machine can be slow to start a stub. A stub's
// sleep outlasts limit, so a Notify that waits for it is late.
func TestNotifyFailures(t *testing.T) {
	const short, long, limit = 500 * time.Millisecond, time.Minute, 20 * time.Second
	for _, c := range []struct {
		name, script string
		bound        time.Duration
		want         string // in the error; "" is no error
	}{
		{"a failure", sh + "echo no such service >&2; exit 1", long, "exit status 1: no such service"},
		{"a silent failure", sh + "exit 1", long, "exit status 1"},
		{"a program that cannot start", "#!/no/such/sh\n", long, "no such file"},
		{"a hang", sh + "exec /bin/sleep 30", short, "did not end within 500ms"},
		{"a hang in a child that holds stderr", sh + "/bin/sleep 30; exit 0", short, "did not end within 500ms"},
		{"a child that holds stderr after success", sh + "/bin/sleep 30 &", long, ""},
	} {
		for _, system := range bothSystems {
			t.Run(c.name+" on "+system, func(t *testing.T) {
				stubs(t, c.script)
				d := shown(system, nil)
				d.Bound = c.bound
				start := time.Now()
				err := d.Notify("title", "text")
				if took := time.Since(start); took > limit {
					t.Errorf("Notify took %s, want under %s", took, limit)
				}
				if c.want == "" {
					if err != nil {
						t.Errorf("Notify: %v, want no error", err)
					}
					return
				}
				if err == nil || !strings.Contains(err.Error(), d.program()) || !strings.Contains(err.Error(), c.want) {
					t.Errorf("Notify: %v, want an error that names %s and %q", err, d.program(), c.want)
				}
			})
		}
	}
}

// The end of Ctx kills a program that runs, long before its bound, and starts none once it has ended. If Notify did
// not take it, a signal to wait --lead would leave osascript running: this goes red.
func TestNotifyCtx(t *testing.T) {
	for _, system := range bothSystems {
		t.Run(system, func(t *testing.T) {
			dir := stubs(t, sh+`echo $$ >"${0%/*}/args"; exec /bin/sleep 30`)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			d := shown(system, nil)
			d.Ctx, d.Bound = ctx, time.Minute
			go func() {
				for recordedRaw(dir) == "" && ctx.Err() == nil {
					time.Sleep(10 * time.Millisecond)
				}
				cancel()
			}()
			began := time.Now()
			err := d.Notify("t", "x")
			if err == nil || !strings.Contains(err.Error(), "was stopped before it ended") || time.Since(began) > 20*time.Second {
				t.Errorf("Notify: %v after %v; want it stopped at once", err, time.Since(began))
			}
			if err := os.Remove(filepath.Join(dir, "args")); err != nil {
				t.Fatal(err)
			}
			if err := d.Notify("t", "x"); err == nil || recordedRaw(dir) != "" {
				t.Errorf("Notify once Ctx has ended: %v, and a stub ran: %t; want an error and no start", err, recordedRaw(dir) != "")
			}
		})
	}
}

// recordedRaw is what a stub in dir wrote, "" for nothing yet.
func recordedRaw(dir string) string {
	b, _ := os.ReadFile(filepath.Join(dir, "args"))
	return string(b)
}
