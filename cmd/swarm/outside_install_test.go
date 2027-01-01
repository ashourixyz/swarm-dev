package main

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/desktop"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/outsidejob"
)

const (
	outsideInstallTestID = "swarm-dev@swarm-dev-pre"
	// outsideInstallTestWords is the user's yes, and outsideInstallTestAsked its field in events.tsv.
	outsideInstallTestWords = "yes, please\n"
	outsideInstallTestAsked = "asked=yes%2C+please"
)

// outsideInstallStub is launchctl and systemctl, by the name it runs under. It notes each call in <bin>/calls
// and keeps its state beside that: loaded is there while the job is. A test makes bad-load there for a load
// that fails once it has loaded the job, and bad-ask for a scheduler that gives no answer. A second
// bootstrap is refused, as launchd refuses one.
const outsideInstallStub = `#!/bin/sh
d=${0%/*}
echo "${0##*/} $*" >>"$d/calls"
units=$HOME/.config/systemd/user
link=$units/timers.target.wants/swarm-dev.outside-check.timer
ends() { [ ! -e "$d/$1" ] || { echo "$1" >&2; exit 5; }; }
case "${0##*/} $1 $2" in
"launchctl bootstrap "*) [ ! -e "$d/loaded" ] || { echo "already loaded" >&2; exit 37; }; echo >"$d/loaded"; ends bad-load;;
"launchctl bootout "*) [ -e "$d/loaded" ] || exit 3; ends bad-ask; /bin/rm "$d/loaded";;
"launchctl print "*) ends bad-ask; [ -e "$d/loaded" ] || exit 113;;
"systemctl --user enable") /bin/mkdir -p "${link%/*}"; /bin/ln -sf "$units/$4" "$link"; echo >"$d/loaded"; ends bad-load;;
"systemctl --user disable") ends bad-ask; [ -e "$units/$4" ] || exit 1; /bin/rm -f "$link" "$d/loaded";;
"systemctl --user stop") ends bad-ask; /bin/rm -f "$d/loaded";;
"systemctl --user is-active") ends bad-ask; shift 2
	for u in "$@"; do if [ -e "$d/loaded" ] && [ "${u##*.}" = timer ]; then echo active; else echo inactive; fi; done;;
"systemctl --user is-enabled") [ -e "$units/$3" ] || { echo not-found; exit 4; }; [ -L "$link" ] && echo enabled || { echo disabled; exit 1; };;
esac
`

// outsideInstallMachine is a machine of one system, with a temp HOME, the plugin installed in it, a project,
// and a folder of stubs that is the whole of PATH, so no real scheduler is ever found.
type outsideInstallMachine struct {
	mac                                   bool
	root, home, proj, plugin, record, bin string
	deps                                  outsideInstallDeps
}

func outsideInstallNew(t *testing.T, mac bool) *outsideInstallMachine {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	tellMust(t, err)
	m := &outsideInstallMachine{mac: mac, root: root, home: root + "/home", proj: root + "/proj", bin: root + "/bin"}
	m.plugin, m.record = m.home+"/.claude/plugins/cache/pre/swarm-dev/1.2", m.home+"/.claude/plugins/installed_plugins.json"
	tellMust(t, errors.Join(os.MkdirAll(m.proj+"/.swarm", 0o755), os.Mkdir(m.bin, 0o755)))
	tellWrite(t, m.plugin+"/swarm", "the binary")
	m.records(t, `{"scope": "user", "installPath": "`+m.plugin+`"}`)
	for _, name := range []string{"launchctl", "systemctl", "osascript", "notify-send"} {
		writeExecutable(t, m.bin+"/"+name, outsideInstallStub)
	}
	for k, v := range map[string]string{"HOME": m.home, "PATH": m.bin, "DISPLAY": ":0", "CLAUDE_CONFIG_DIR": "", "SWARM_NOTIFY": "",
		"SSH_CONNECTION": "", "SSH_TTY": "", "CODEX_SANDBOX": "", "XDG_CONFIG_HOME": ""} {
		t.Setenv(k, v)
	}
	system := "linux"
	if mac {
		system = "darwin"
	}
	m.deps = outsideInstallDeps{store: store.Files{}, table: map[string]entry{outsidejob.RunCommand: {}},
		exe: func() (string, error) { return m.plugin + "/swarm", nil },
		// A busy Mac can take seconds over a new script's first run.
		desktop: desktop.Desktop{OS: system, Bound: time.Minute, ConsoleOwner: func() (int, error) { return os.Getuid(), nil }}}
	return m
}

// records makes Claude Code's record hold entries for the plugin.
func (m *outsideInstallMachine) records(t *testing.T, entries string) {
	t.Helper()
	tellWrite(t, m.record, `{"version": 2, "plugins": {"`+outsideInstallTestID+`": [`+entries+`]}}`)
}

// run runs swarm.sh outside-check with args in the project, as swarm.sh dispatches it.
func (m *outsideInstallMachine) run(args ...string) (code int, stdout, stderr string) {
	var out, errs bytes.Buffer
	c := &call{stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{}, dispatched: true,
		frame: frame{home: m.plugin, project: m.proj, board: m.proj + "/docs", eventsLog: m.proj + "/.swarm/events.tsv"}}
	table := map[string]entry{outsideInstallName: {run: func(c *call) int { return outsideInstallCmd(c, m.deps) }}}
	code = run(table, append([]string{outsideInstallName}, args...), c)
	return code, out.String(), errs.String()
}

// install runs --install with the user's yes.
func (m *outsideInstallMachine) install(t *testing.T) (code int, stdout, stderr string) {
	t.Helper()
	words := m.root + "/words"
	tellWrite(t, words, outsideInstallTestWords)
	return m.run("--install", "--asked-file", words)
}

// installed runs --install, which must work, and forgets the calls it made.
func (m *outsideInstallMachine) installed(t *testing.T) {
	t.Helper()
	if code, _, stderr := m.install(t); code != 0 || !m.loaded() {
		t.Fatalf("--install: exit %d, loaded %t, %s", code, m.loaded(), stderr)
	}
	tellMust(t, os.Remove(m.bin+"/calls"))
}

// calls is each call of a stub, in order, by what it asked: bootstrap, enable and so on.
func (m *outsideInstallMachine) calls(t *testing.T) []string {
	t.Helper()
	b, err := os.ReadFile(m.bin + "/calls")
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	tellMust(t, err)
	var verbs []string
	for _, call := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
		words := strings.Fields(strings.ReplaceAll(call, "--user ", ""))
		verbs = append(verbs, words[1])
	}
	return verbs
}

func (m *outsideInstallMachine) loaded() bool { return store.Files{}.IsFile(m.bin + "/loaded") }

// verbs are the calls that load the job and that unload it.
func (m *outsideInstallMachine) verbs() (load, unload string) {
	if m.mac {
		return "bootstrap", "bootout"
	}
	return "enable", "disable"
}

// files is each file and symlink in HOME but the plugin's own, with its mode and what it holds.
func (m *outsideInstallMachine) files(t *testing.T) []string {
	t.Helper()
	var all []string
	tellMust(t, filepath.WalkDir(m.home, func(path string, e fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case path == m.home+"/.claude":
			return fs.SkipDir
		case e.IsDir():
			return nil
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		holds, err := os.Readlink(path)
		if err != nil {
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			holds = string(b)
		}
		all = append(all, fmt.Sprintf("%s %s %s", strings.TrimPrefix(path, m.home), info.Mode(), holds))
		return nil
	}))
	return all
}

// argv is what the job runs, parsed back from its file as the scheduler reads it.
func (m *outsideInstallMachine) argv(t *testing.T) []string {
	t.Helper()
	b, err := os.ReadFile(outsidejob.JobFiles(m.mac, m.home)[0])
	tellMust(t, err)
	if m.mac {
		var job struct {
			Args []string `xml:"dict>array>string"`
		}
		tellMust(t, xml.Unmarshal(b, &job))
		return job.Args
	}
	_, line, _ := strings.Cut(string(b), "\nExecStart=")
	line, _, _ = strings.Cut(line, "\n")
	return strings.Split(strings.Trim(line, `"`), `" "`)
}

// outsideInstallBoth runs test on a machine of each system.
func outsideInstallBoth(t *testing.T, name string, test func(t *testing.T, m *outsideInstallMachine)) {
	t.Helper()
	for system, mac := range map[string]bool{"macOS": true, "Linux": false} {
		t.Run(name+" on "+system, func(t *testing.T) { test(t, outsideInstallNew(t, mac)) })
	}
}

// If --install wrote another job, left the copy or the user's words out, or loaded twice, or if --remove left
// the job loaded or a file behind, this goes red.
func TestOutsideInstallAndRemove(t *testing.T) {
	outsideInstallBoth(t, "both forms", func(t *testing.T, m *outsideInstallMachine) {
		load, unload := m.verbs()
		count := func(verb string) int {
			return len(slices.DeleteFunc(m.calls(t), func(v string) bool { return v != verb }))
		}
		code, stdout, stderr := m.install(t)
		if code != 0 || stderr != "" || !m.loaded() || count(load) != 1 {
			t.Fatalf("--install: exit %d, %q, loaded %t after %q; want 0, nothing and one %s", code, stderr, m.loaded(), m.calls(t), load)
		}
		program := m.home + "/.swarm/outside-check/swarm"
		if got, want := m.argv(t), []string{program, "_outside-run", outsideInstallTestID, m.record}; !slices.Equal(got, want) || !filepath.IsAbs(got[3]) {
			t.Errorf("the job runs %q, want %q", got, want)
		}
		if got, want := m.files(t), "/.swarm/outside-check/swarm -rwx------ the binary"; !slices.Contains(got, want) {
			t.Errorf("HOME holds %q, want %q there", got, want)
		}
		for _, path := range append(outsidejob.JobFiles(m.mac, m.home), program) {
			if !strings.Contains(stdout, "outside-check: wrote "+path+"\n") {
				t.Errorf("--install does not say that it wrote %s:\n%s", path, stdout)
			}
		}
		tellMust(t, errors.Join(outsidejob.WriteRun(store.Files{}, m.home, outsidejob.Run{}), os.Remove(m.bin+"/calls")))

		before := m.files(t)
		code, stdout, stderr = m.run("--remove")
		if code != 0 || stderr != "" || m.loaded() || count(unload) != 1 {
			t.Errorf("--remove: exit %d, %q, loaded %t after %q; want 0, nothing and one %s", code, stderr, m.loaded(), m.calls(t), unload)
		}
		if got := m.files(t); got != nil {
			t.Errorf("--remove left %q", got)
		}
		if _, err := os.Lstat(filepath.Dir(program)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("--remove left the job's folder: %v", err)
		}
		for _, file := range before {
			path, _, _ := strings.Cut(file, " ")
			// systemd's own disable takes the link out before the command looks for it.
			if !strings.Contains(stdout, "outside-check: removed "+m.home+path+"\n") && !strings.Contains(path, ".wants/") {
				t.Errorf("--remove does not say that it removed %s:\n%s", path, stdout)
			}
		}
		if calls := m.calls(t); !m.mac && calls[len(calls)-1] != "daemon-reload" {
			t.Errorf("--remove made the calls %q; want daemon-reload last", calls)
		}
		want := []string{"outside-check|--install|ok ~~ " + outsideInstallTestAsked, "outside-check|--remove|ok"}
		if got := mainLoggedLines(t, m.proj); !slices.Equal(got, want) {
			t.Errorf("events.tsv holds %q, want %q", got, want)
		}

		if code, stdout, stderr = m.run("--remove"); code != 0 || stderr != "" || !strings.Contains(stdout, "nothing was installed\n") {
			t.Errorf("a second --remove: exit %d, %q, %q; want 0 and that nothing was installed", code, stdout, stderr)
		}
	})
}

// If --remove stopped at a part that is missing, or left systemd's link to a timer whose file is gone, a case
// goes red.
func TestOutsideInstallRemovesWhatIsLeft(t *testing.T) {
	outsideInstallBoth(t, "each part missing", func(t *testing.T, m *outsideInstallMachine) {
		parts := append(outsidejob.JobFiles(m.mac, m.home), outsidejob.JobLinks(m.mac, m.home)...)
		for _, part := range append(parts, outsidejob.Program(m.home), outsidejob.Folder(m.home), m.home+"/.swarm", m.bin+"/loaded") {
			m.installed(t)
			tellMust(t, os.RemoveAll(part))
			code, stdout, stderr := m.run("--remove")
			if files := m.files(t); code != 0 || m.loaded() || files != nil || strings.Contains(stdout, "nothing was installed") {
				t.Errorf("with no %s: exit %d, %s%s, loaded %t, left %q; want it all out", part, code, stdout, stderr, m.loaded(), files)
			}
		}
	})
}

// If --remove stopped on SWARM_NOTIFY=off, which never reaches the job, the job would go on notifying: this goes
// red.
func TestOutsideInstallRemovesWithNotifyOff(t *testing.T) {
	outsideInstallBoth(t, "a loaded job", func(t *testing.T, m *outsideInstallMachine) {
		m.installed(t)
		t.Setenv("SWARM_NOTIFY", "off")
		code, stdout, stderr := m.run("--remove")
		if files := m.files(t); code != 0 || stderr != "" || m.loaded() || files != nil || !strings.Contains(stdout, "unloaded "+outsidejob.Label+"\n") {
			t.Errorf("exit %d, %q, %q, loaded %t, files %q; want 0, the unload said and neither left", code, stdout, stderr, m.loaded(), files)
		}
	})
}

// If this test binary, run as the command, could start a scheduler that is not in the temp folder, a test
// here could reach the real one: this goes red. The one it must not start is a stub, as TMPDIR names another
// folder.
func TestOutsideInstallEntryHeldOffTheRealScheduler(t *testing.T) {
	m := outsideInstallNew(t, runtime.GOOS == "darwin")
	m.installed(t)
	t.Setenv("SWARM_FORBID_PROJECT", "") // its check runs git, which is not on PATH here
	env := []string{envDispatched + "=1", envHome + "=" + m.plugin, envProject + "=" + m.proj, envBoard + "=" + m.proj + "/docs",
		"TMPDIR=" + t.TempDir()}
	code, _, stderr := runMain(t, env, "", outsideInstallName, "--remove")
	if code != outsideInstallFailed || !strings.Contains(stderr, "a test may start only a stub in ") || m.calls(t) != nil || !m.loaded() {
		t.Errorf("exit %d, %q, calls %q, loaded %t; want %d, the hold's words, none and the job still there", code, stderr, m.calls(t), m.loaded(), outsideInstallFailed)
	}
}

// If --install went on without words from the user, a case goes red.
func TestOutsideInstallNeedsTheUsersYes(t *testing.T) {
	outsideInstallBoth(t, "no words", func(t *testing.T, m *outsideInstallMachine) {
		tellWrite(t, m.root+"/empty", " \n\t")
		for _, c := range []struct {
			args []string
			code int
			want string
		}{
			{[]string{"--install"}, exitUsage, outsideInstallUsage},
			{[]string{"--install", "--asked-file"}, exitUsage, outsideInstallUsage},
			{[]string{"--install", "--asked-file", m.root + "/empty"}, outsideInstallFailed, "holds no words"},
			{[]string{"--install", "--asked-file", m.root + "/missing"}, outsideInstallFailed, "cannot read " + m.root + "/missing"},
		} {
			code, _, stderr := m.run(c.args...)
			if files := m.files(t); code != c.code || !strings.Contains(stderr, c.want) || files != nil || m.calls(t) != nil {
				t.Errorf("%q: exit %d, %q, files %q, calls %q; want %d, %q and neither", c.args, code, stderr, files, m.calls(t), c.code, c.want)
			}
		}
	})
}

// If other arguments did anything but print the usage, this goes red.
func TestOutsideInstallUsage(t *testing.T) {
	m := outsideInstallNew(t, true)
	for _, args := range [][]string{nil, {""}, {"--remove", "x"}, {"--remove", "--install"}, {"--install", "x", "y"}, {"--install", "--asked-file", "f", "x"}, {"--status"}} {
		got := runFixture(t, handoff(), "", append([]string{outsideInstallName}, args...)...)
		if want := "swarm: " + outsideInstallUsage + "\n"; got.code != exitUsage || got.stdout != "" || got.stderr != want || m.files(t) != nil {
			t.Errorf("%q: exit %d, %q, %q; want %d, nothing and %q", args, got.code, got.stdout, got.stderr, exitUsage, want)
		}
	}
}

// If the binary's own entry were left out, or reached another system's scheduler than this machine's, this goes
// red. It runs the command as swarm.sh does, in a process of its own.
func TestOutsideInstallEntry(t *testing.T) {
	m := outsideInstallNew(t, runtime.GOOS == "darwin")
	m.installed(t)
	t.Setenv("SWARM_FORBID_PROJECT", "") // its check runs git, which is not on PATH here
	env := []string{envDispatched + "=1", envHome + "=" + m.plugin, envProject + "=" + m.proj, envBoard + "=" + m.proj + "/docs",
		frameEnvEventsLog + "=" + m.proj + "/.swarm/events.tsv"}
	code, stdout, stderr := runMain(t, env, "", outsideInstallName, "--remove")
	if files := m.files(t); code != 0 || m.loaded() || files != nil {
		t.Errorf("exit %d, %q, %q, loaded %t, files %q; want 0 and neither", code, stdout, stderr, m.loaded(), files)
	}
	if got, want := mainLoggedLines(t, m.proj), "outside-check|--remove|ok"; len(got) != 2 || got[1] != want {
		t.Errorf("events.tsv holds %q, want %q second", got, want)
	}
}

// If an agent's session could install or remove the job, or a HOME that is no absolute path put the job's
// files in the folder the command runs in, a case goes red.
func TestOutsideInstallRefusesTheSession(t *testing.T) {
	for _, c := range []struct{ name, value, want string }{
		{"SWARM_AGENT", "a-builder", "an agent's session"},
		{"SWARM_GH_CALLER", "a-builder", "an agent's session"},
		{"HOME", "home", "HOME is not an absolute path"},
		{"HOME", "", "HOME is not an absolute path"},
	} {
		outsideInstallBoth(t, c.name+"="+c.value, func(t *testing.T, m *outsideInstallMachine) {
			m.installed(t)
			before := m.files(t)
			t.Setenv("CLAUDE_CONFIG_DIR", m.home+"/.claude")
			t.Chdir(m.root)
			t.Setenv(c.name, c.value)
			for form, run := range map[string]func() (int, string, string){
				"--install": func() (int, string, string) { return m.install(t) },
				"--remove":  func() (int, string, string) { return m.run("--remove") },
			} {
				code, _, stderr := run()
				if code != outsideInstallFailed || !strings.Contains(stderr, c.want) || m.calls(t) != nil || !slices.Equal(m.files(t), before) {
					t.Errorf("%s: exit %d, %q, calls %q; want %d, %q, no call and the files as they were", form, code, stderr, m.calls(t), outsideInstallFailed, c.want)
				}
			}
		})
	}
}

// If one reason to refuse were dropped, or read once something was written or loaded, a case goes red. The
// two paths cases are of a record that names a folder this copy's only starts as, and the reverse.
func TestOutsideInstallRefusesTheCopy(t *testing.T) {
	at := func(scope, path string) string { return `{"scope": "` + scope + `", "installPath": "` + path + `"}` }
	for _, c := range []struct {
		name string
		set  func(t *testing.T, m *outsideInstallMachine)
		want string
	}{
		{"no record of the folder", func(t *testing.T, m *outsideInstallMachine) { m.records(t, at("user", m.home+"/elsewhere")) }, "has 0 plugins installed at"},
		{"a recorded path the folder's starts as", func(t *testing.T, m *outsideInstallMachine) {
			m.records(t, at("user", strings.TrimSuffix(m.plugin, ".2")))
		}, "has 0 plugins installed at"},
		{"a recorded path that starts as the folder's", func(t *testing.T, m *outsideInstallMachine) { m.records(t, at("user", m.plugin+".3")) }, "has 0 plugins installed at"},
		{"SWARMDEV_BIN names another file", func(t *testing.T, m *outsideInstallMachine) {
			tellWrite(t, m.root+"/other", "the binary")
			m.deps.exe = func() (string, error) { return m.root + "/other", nil }
		}, "this process runs "},
		{"a project's entry", func(t *testing.T, m *outsideInstallMachine) { m.records(t, at("project", m.plugin)) }, "has no user entries for " + outsideInstallTestID},
		{"a project's entry, and the user's for another folder", func(t *testing.T, m *outsideInstallMachine) {
			m.records(t, at("project", m.plugin)+", "+at("user", m.home+"/elsewhere"))
		}, "and this copy is at "},
		{"a relative record", func(t *testing.T, m *outsideInstallMachine) {
			t.Chdir(m.home)
			t.Setenv("CLAUDE_CONFIG_DIR", ".claude")
		}, "is not absolute"},
		{"no entry for the job to run", func(_ *testing.T, m *outsideInstallMachine) { m.deps.table = nil }, "has no _outside-run"},
	} {
		outsideInstallBoth(t, c.name, func(t *testing.T, m *outsideInstallMachine) {
			c.set(t, m)
			code, _, stderr := m.install(t)
			if files := m.files(t); code != outsideInstallFailed || !strings.Contains(stderr, c.want) || files != nil || m.calls(t) != nil {
				t.Errorf("exit %d, %q, files %q, calls %q; want %d, %q and neither", code, stderr, files, m.calls(t), outsideInstallFailed, c.want)
			}
		})
	}
}

// If a second --install did not unload the job first, or kept the old program, this goes red.
func TestOutsideInstallAgain(t *testing.T) {
	outsideInstallBoth(t, "over a loaded job", func(t *testing.T, m *outsideInstallMachine) {
		m.installed(t)
		tellWrite(t, m.plugin+"/swarm", "the newer binary")
		code, _, stderr := m.install(t)
		load, unload := m.verbs()
		calls := m.calls(t)
		if out, in := slices.Index(calls, unload), slices.Index(calls, load); code != 0 || !m.loaded() || out < 0 || in < out {
			t.Errorf("exit %d, %q, loaded %t, calls %q; want 0, and %s before %s", code, stderr, m.loaded(), calls, unload, load)
		}
		if files := m.files(t); !slices.Contains(files, "/.swarm/outside-check/swarm -rwx------ the newer binary") {
			t.Errorf("HOME holds %q, want the newer binary", files)
		}
	})
}

// If a load that fails, once it has loaded the job, left the job loaded, linked or written, a case goes red.
func TestOutsideInstallLoadFails(t *testing.T) {
	for _, over := range []bool{false, true} {
		outsideInstallBoth(t, fmt.Sprintf("over an old job %t", over), func(t *testing.T, m *outsideInstallMachine) {
			if over {
				m.installed(t)
			}
			tellWrite(t, m.bin+"/bad-load", "")
			code, stdout, stderr := m.install(t)
			if files := m.files(t); code != outsideInstallFailed || m.loaded() || files != nil {
				t.Errorf("exit %d, loaded %t, files %q; want %d and neither", code, m.loaded(), files, outsideInstallFailed)
			}
			if !strings.Contains(stderr, "the job was not installed: ") || !strings.Contains(stderr, ": bad-load; so all of it was taken out again\n") || strings.Contains(stdout, "every 5 minutes") {
				t.Errorf("it says %q and %q; want why, and that all was taken out", stdout, stderr)
			}
		})
	}
}

// If a write that fails left the rest of the job, or hid what it could not take out, this goes red.
func TestOutsideInstallWriteFails(t *testing.T) {
	outsideInstallBoth(t, "a folder in the program's place", func(t *testing.T, m *outsideInstallMachine) {
		m.installed(t)
		program := outsidejob.Program(m.home)
		tellMust(t, os.Remove(program))
		tellWrite(t, program+"/mine", "x")
		code, _, stderr := m.install(t)
		if files, want := m.files(t), []string{"/.swarm/outside-check/swarm/mine -rw-r--r-- x"}; code != outsideInstallFailed || m.loaded() || !slices.Equal(files, want) {
			t.Errorf("exit %d, loaded %t, files %q; want %d, no job and %q", code, m.loaded(), files, outsideInstallFailed, want)
		}
		if !strings.Contains(stderr, "left "+program+": ") || strings.Count(stderr, "\n") != 1 {
			t.Errorf("it says %q; want one line that names %s", stderr, program)
		}
	})
}

// outsideInstallStill is a desktop whose scheduler still holds the job once the unload stops waiting.
type outsideInstallStill struct{ desktop.Desktop }

func (outsideInstallStill) UnloadJob(string) (iface.JobAnswer, error) {
	return iface.JobStill, errors.New("still loaded after 1m10s")
}

// If either form deleted or wrote a file while the scheduler may still hold the job, a case goes red.
func TestOutsideInstallKeepsAJobStillLoaded(t *testing.T) {
	for _, c := range []struct {
		name string
		set  func(t *testing.T, m *outsideInstallMachine)
		want string
	}{
		{"an unload that fails", func(t *testing.T, m *outsideInstallMachine) { tellWrite(t, m.bin+"/bad-ask", "") }, "bad-ask"},
		{"a job still loaded at the limit", func(_ *testing.T, m *outsideInstallMachine) {
			m.deps.desktop = outsideInstallStill{m.deps.desktop.(desktop.Desktop)}
		}, "still loaded after 1m10s"},
	} {
		outsideInstallBoth(t, c.name, func(t *testing.T, m *outsideInstallMachine) {
			m.installed(t)
			before := m.files(t)
			tellWrite(t, m.plugin+"/swarm", "the newer binary")
			c.set(t, m)
			for form, run := range map[string]func() (int, string, string){
				"--install": func() (int, string, string) { return m.install(t) },
				"--remove":  func() (int, string, string) { return m.run("--remove") },
			} {
				code, _, stderr := run()
				if code != outsideInstallFailed || !strings.Contains(stderr, c.want) {
					t.Errorf("%s: exit %d, %q; want %d and %q", form, code, stderr, outsideInstallFailed, c.want)
				}
				if got := m.files(t); !m.loaded() || !slices.Equal(got, before) {
					t.Errorf("%s: loaded %t, files\n %q\nwant them as they were\n %q", form, m.loaded(), got, before)
				}
			}
		})
	}
}

// If --remove refused before its unload for a folder that others can write, deleted a file in it, or did not
// name it, a case goes red.
func TestOutsideInstallRemoveUnsafeFolder(t *testing.T) {
	for _, own := range []bool{true, false} {
		outsideInstallBoth(t, fmt.Sprintf("the job's own folder %t", own), func(t *testing.T, m *outsideInstallMachine) {
			m.installed(t)
			unsafe := filepath.Dir(outsidejob.JobFiles(m.mac, m.home)[0])
			if own {
				unsafe = outsidejob.Folder(m.home)
			}
			tellMust(t, os.Chmod(unsafe, 0o777))
			in := func(file string) bool {
				return strings.HasPrefix(m.home+file, unsafe+"/") && !strings.Contains(file, ".wants/")
			}
			want := slices.DeleteFunc(m.files(t), func(file string) bool { return !in(file) })
			code, _, stderr := m.run("--remove")
			if got := m.files(t); code != outsideInstallFailed || m.loaded() || len(want) == 0 || !slices.Equal(got, want) {
				t.Errorf("exit %d, loaded %t, files %q; want %d, no job and %q", code, m.loaded(), got, outsideInstallFailed, want)
			}
			if !strings.Contains(stderr, unsafe+" is not safe to use: other users can write to it") {
				t.Errorf("it says %q; want %s named", stderr, unsafe)
			}
		})
	}
}

// If a second --install unloaded the old job before it had read every reason to refuse, a case goes red.
func TestOutsideInstallRefusalKeepsTheOldJob(t *testing.T) {
	for _, c := range []struct {
		name string
		set  func(t *testing.T, m *outsideInstallMachine)
		want string
	}{
		{"SWARM_NOTIFY=off", func(t *testing.T, _ *outsideInstallMachine) { t.Setenv("SWARM_NOTIFY", "off") }, "SWARM_NOTIFY is off"},
		{"Hidden", func(t *testing.T, _ *outsideInstallMachine) { t.Setenv("SSH_TTY", "/dev/pts/1") }, "over SSH"},
		{"a value no job file can hold", func(t *testing.T, _ *outsideInstallMachine) { t.Setenv("XDG_CONFIG_HOME", "/a\nb") }, "XDG_CONFIG_HOME holds a control character"},
		{"an unsafe folder of the job's", func(t *testing.T, m *outsideInstallMachine) { tellMust(t, os.Chmod(m.home+"/.swarm", 0o777)) }, "/.swarm is not safe"},
		{"an unsafe folder of the scheduler's", func(t *testing.T, m *outsideInstallMachine) {
			tellMust(t, os.Chmod(filepath.Dir(outsidejob.JobFiles(m.mac, m.home)[0]), 0o777))
		}, " is not safe"},
	} {
		outsideInstallBoth(t, c.name, func(t *testing.T, m *outsideInstallMachine) {
			m.installed(t)
			before := m.files(t)
			tellWrite(t, m.plugin+"/swarm", "the newer binary")
			c.set(t, m)
			code, _, stderr := m.install(t)
			if code != outsideInstallFailed || !strings.Contains(stderr, c.want) || m.calls(t) != nil || !m.loaded() || !slices.Equal(m.files(t), before) {
				t.Errorf("exit %d, %q, calls %q, loaded %t, files %q; want %d, %q, no call and the job as it was", code, stderr, m.calls(t), m.loaded(), m.files(t), outsideInstallFailed, c.want)
			}
		})
	}
}
