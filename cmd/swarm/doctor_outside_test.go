package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/desktop"
	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/outsidejob"
)

const (
	doctorOutsideID      = "swarm-dev@swarm-dev-pre"
	doctorOutsideUser    = "doctor-outside-user"
	doctorOutsideInstall = "swarm.sh outside-check --install --asked-file <file>, with the user's yes in <file>"
	doctorOutsideNone    = "ok: outside check: not installed, so nothing tells you when the lead stops. To install it, run " + doctorOutsideInstall +
		". It does not run while this machine sleeps"
	doctorOutsideLogoutLine = ". It stops when you log out, unless you run loginctl enable-linger"
)

// doctorOutsideDesktop is a desktop that shows nothing and whose scheduler answers loaded and err.
type doctorOutsideDesktop struct {
	iface.Desktop
	loaded bool
	err    error
}

func (d doctorOutsideDesktop) Hidden() string                 { return "a test" }
func (d doctorOutsideDesktop) JobLoaded(string) (bool, error) { return d.loaded, d.err }

// doctorOutsideMachine is a machine where no other check is missing, with two listed projects and a linger
// file for its user.
type doctorOutsideMachine struct {
	*doctorNotifyProject
	root, home string
	mac        bool
}

func doctorOutsideNew(t *testing.T, mac bool) *doctorOutsideMachine {
	t.Helper()
	p := doctorNotifyNew(t)
	root := filepath.Dir(p.dir)
	m := &doctorOutsideMachine{doctorNotifyProject: p, root: root, home: root + "/home", mac: mac}
	t.Setenv("USER", doctorOutsideUser)
	t.Setenv("SWARM_PROJECTS", root+"/projects")
	m.write(t, "linger/"+doctorOutsideUser, "")
	m.reset(t)
	return m
}

// reset takes out what install, ran and version made, and lists the two projects again. A table shares one
// machine through it, as a Mac takes most of a second to start each new stub for the first time.
func (m *doctorOutsideMachine) reset(t *testing.T) {
	t.Helper()
	for _, name := range []string{"home/.swarm", "home/Library", "home/.config", "1.2.3", "record.json"} {
		initMust(t, os.RemoveAll(filepath.Join(m.root, name)))
	}
	m.write(t, "projects", "/w/a\n/w/b\n")
}

// write makes the file name under root hold text, its folders too.
func (m *doctorOutsideMachine) write(t *testing.T, name, text string) {
	t.Helper()
	path := filepath.Join(m.root, name)
	initMust(t, os.MkdirAll(filepath.Dir(path), 0o755))
	initMust(t, os.WriteFile(path, []byte(text), 0o644))
}

// version puts the installed version v in Claude Code's record and its folder.
func (m *doctorOutsideMachine) version(t *testing.T, v string) {
	t.Helper()
	m.write(t, v+"/.claude-plugin/plugin.json", `{"version": "`+v+`"}`)
	writeExecutable(t, filepath.Join(m.root, v, "swarm"), "#!/bin/sh\n")
	m.write(t, "record.json", `{"plugins": {"`+doctorOutsideID+`": [{"scope": "user", "installPath": "`+m.root+"/"+v+`"}]}}`)
}

// install writes the job as outside-check --install does, ago before now, over version 1.2.3.
func (m *doctorOutsideMachine) install(t *testing.T, ago time.Duration) {
	t.Helper()
	m.version(t, "1.2.3")
	files, err := outsidejob.Files(m.mac, os.LookupEnv, doctorOutsideID, m.root+"/record.json")
	initMust(t, err)
	initMust(t, outsidejob.WriteProgram(store.Files{}, m.home, []byte("#!/bin/sh\n")))
	initMust(t, outsidejob.WriteFiles(store.Files{}, m.home, files))
	for _, f := range files {
		initMust(t, os.Chtimes(f.Path, m.now.Add(-ago), m.now.Add(-ago)))
	}
}

// ran writes the record of a run that began a minute before whole ago, or of one cut short then.
func (m *doctorOutsideMachine) ran(t *testing.T, ago time.Duration, missed ...string) {
	t.Helper()
	whole := m.now.Add(-ago)
	initMust(t, outsidejob.WriteRun(store.Files{}, m.home, outsidejob.Run{Began: whole.Add(-time.Minute), Whole: whole, Missed: missed}))
}

// run is doctor's outside check line, with <root> for root, and doctor's exit.
func (m *doctorOutsideMachine) run(t *testing.T, desk iface.Desktop) (string, int) {
	t.Helper()
	env := append(handoff(), envProject+"="+m.dir, "SWARMDEV_CFG_codex=off", "SWARMDEV_CFG_merge=human")
	got := runFunc(t, env, "", func(c *call) int {
		return doctorCmd(c, doctorDeps{host: gh.Host{}, repo: git.Repo{}, runner: herdr.Runner{}, desktop: desk, mac: m.mac,
			linger: m.root + "/linger", getenv: func(name string) string { return m.env[name] }, now: func() time.Time { return m.now }})
	})
	lines := strings.Split(strings.TrimSuffix(got.stdout, "\n"), "\n")
	return strings.ReplaceAll(lines[len(lines)-1], m.root, doctorMachineRoot), got.code
}

// doctorOutsideBoth runs test on a Mac and on Linux, on either machine.
func doctorOutsideBoth(t *testing.T, test func(t *testing.T, m *doctorOutsideMachine)) {
	t.Helper()
	for name, mac := range map[string]bool{"mac": true, "linux": false} {
		t.Run(name, func(t *testing.T) { test(t, doctorOutsideNew(t, mac)) })
	}
}

// If doctor says ok of a job that never ran, ran long ago or checked nothing, fails for anything but a part
// that is gone, or words a state another way, this goes red.
func TestDoctorOutsideStates(t *testing.T) {
	const (
		ran    = "outside check: installed, last ran "
		runs   = ", runs 1.2.3, the installed one"
		slept  = ". This machine may have slept, so run swarm.sh doctor again in 5 minutes"
		sleeps = ". It does not run while this machine sleeps"
		broken = "missing: outside check: installed, but "
	)
	up := doctorOutsideDesktop{loaded: true}
	cases := []struct {
		name string
		desk doctorOutsideDesktop
		set  func(t *testing.T, m *doctorOutsideMachine)
		want string
		code int
	}{
		{"not installed", up, func(*testing.T, *doctorOutsideMachine) {}, doctorOutsideNone, 0},
		{"ran 3 minutes ago", up, func(t *testing.T, m *doctorOutsideMachine) { m.install(t, time.Hour); m.ran(t, 3*time.Minute) },
			"ok: " + ran + "3 min ago" + runs + sleeps, 0},
		{"installed 2 minutes ago, never ran", up, func(t *testing.T, m *doctorOutsideMachine) { m.install(t, 2*time.Minute) },
			"not confirmed: outside check: installed 2 min ago, no whole run yet" + runs + ". It runs every 5 minutes, so run swarm.sh doctor again in 5 minutes" + sleeps, 0},
		{"installed an hour ago, never ran", up, func(t *testing.T, m *doctorOutsideMachine) { m.install(t, time.Hour) },
			"not confirmed: outside check: installed 1 h ago, no whole run yet" + runs + slept + sleeps, 0},
		{"ran 8 hours ago", up, func(t *testing.T, m *doctorOutsideMachine) { m.install(t, 9*time.Hour); m.ran(t, 8*time.Hour) },
			"not confirmed: " + ran + "8 h ago" + runs + slept + sleeps, 0},
		{"every project failed", up, func(t *testing.T, m *doctorOutsideMachine) {
			m.install(t, time.Hour)
			m.ran(t, 3*time.Minute, "/w/a: gone", "/w/b: it ran past 50s")
		}, "not confirmed: " + ran + "3 min ago" + runs + ". The last run could check no project" + sleeps +
			". The last run could not check: /w/a: gone; /w/b: it ran past 50s", 0},
		{"no project listed", up, func(t *testing.T, m *doctorOutsideMachine) {
			m.install(t, time.Hour)
			m.ran(t, 3*time.Minute)
			m.write(t, "projects", "")
		}, "not confirmed: " + ran + "3 min ago" + runs + ". No project is listed, so it checks none: swarm.sh lead adds each project it leads" + sleeps, 0},
		{"the first run was cut", up, func(t *testing.T, m *doctorOutsideMachine) {
			m.install(t, 2*time.Minute)
			initMust(t, outsidejob.WriteRun(store.Files{}, m.home, outsidejob.Run{Began: m.now.Add(-time.Minute), Missed: []string{"cut at 60s"}}))
		}, "not confirmed: outside check: installed 2 min ago, no whole run yet" + runs + ". The last run began 1 min ago and did not end as a whole one" +
			sleeps + ". The last run could not check: cut at 60s", 0},
		{"the last run failed, minutes after a whole one", up, func(t *testing.T, m *doctorOutsideMachine) {
			m.install(t, time.Hour)
			initMust(t, outsidejob.WriteRun(store.Files{}, m.home, outsidejob.Run{Began: m.now.Add(-time.Minute), Whole: m.now.Add(-6 * time.Minute),
				Missed: []string{"the list of projects could not be read: no answer"}}))
		}, "not confirmed: " + ran + "6 min ago" + runs + ". The last run began 1 min ago and did not end as a whole one" + sleeps +
			". The last run could not check: the list of projects could not be read: no answer", 0},
		{"the clock went back", up, func(t *testing.T, m *doctorOutsideMachine) { m.install(t, time.Hour); m.ran(t, -time.Hour) },
			"not confirmed: " + ran + "at a time later than this machine's clock" + runs + slept + sleeps, 0},
		{"the scheduler could not be asked", doctorOutsideDesktop{err: errors.New("launchctl print:\nno answer")},
			func(t *testing.T, m *doctorOutsideMachine) { m.install(t, time.Hour); m.ran(t, 3*time.Minute) },
			"not confirmed: outside check: could not be read: launchctl print: no answer" + sleeps, 0},
		{"not loaded", doctorOutsideDesktop{}, func(t *testing.T, m *doctorOutsideMachine) { m.install(t, time.Hour); m.ran(t, 3*time.Minute) },
			broken + "the scheduler has not loaded its job" + sleeps + ". Fix: " + doctorOutsideInstall, 1},
		{"no program", up, func(t *testing.T, m *doctorOutsideMachine) {
			m.install(t, time.Hour)
			initMust(t, os.Remove(outsidejob.Program(m.home)))
		}, broken + "there is no program at <root>/home/.swarm/outside-check/swarm" + sleeps + ". Fix: " + doctorOutsideInstall, 1},
		{"the installed version gone", up, func(t *testing.T, m *doctorOutsideMachine) {
			m.install(t, time.Hour)
			initMust(t, os.RemoveAll(m.root+"/1.2.3"))
		}, broken + "the installed version's folder <root>/1.2.3 is not there" + sleeps +
			". Fix: claude plugin uninstall " + doctorOutsideID + ", then claude plugin install " + doctorOutsideID, 1},
		{"the installed version at a relative path", up, func(t *testing.T, m *doctorOutsideMachine) {
			m.install(t, time.Hour)
			m.write(t, "record.json", `{"plugins": {"`+doctorOutsideID+`": [{"scope": "user", "installPath": "."}]}}`)
		}, broken + "the installed version's folder . is not an absolute path" + sleeps +
			". Fix: claude plugin uninstall " + doctorOutsideID + ", then claude plugin install " + doctorOutsideID, 1},
		{"its binary gone", up, func(t *testing.T, m *doctorOutsideMachine) {
			m.install(t, time.Hour)
			initMust(t, os.Remove(m.root+"/1.2.3/swarm"))
		}, broken + "the installed version has no binary at <root>/1.2.3/swarm" + sleeps + ". Fix: bash <root>/1.2.3/bin/swarm.sh version, which fetches it", 1},
		{"the installed version could not be looked at", up, func(t *testing.T, m *doctorOutsideMachine) {
			m.install(t, time.Hour)
			m.write(t, "record.json", `{"plugins": {"`+doctorOutsideID+`": [{"scope": "user", "installPath": "/`+strings.Repeat("v", 300)+`"}]}}`)
		}, "not confirmed: outside check: could not be read: stat /" + strings.Repeat("v", 300) + ": file name too long" + sleeps, 0},
		{"a record that is not JSON", up, func(t *testing.T, m *doctorOutsideMachine) {
			m.install(t, time.Hour)
			m.write(t, "record.json", `{"plugins": {`)
		}, "not confirmed: outside check: could not be read: <root>/record.json is not in the form Claude Code writes" + sleeps, 0},
		{"no record", up, func(t *testing.T, m *doctorOutsideMachine) {
			m.install(t, time.Hour)
			initMust(t, os.Remove(m.root+"/record.json"))
		}, broken + "it finds no installed version to run: <root>/record.json could not be read" + sleeps +
			". Fix: claude plugin install " + doctorOutsideID, 1},
		{"its id gone", up, func(t *testing.T, m *doctorOutsideMachine) {
			m.install(t, time.Hour)
			m.write(t, "record.json", `{"plugins": {"`+doctorOutsideID+`-2": [{"scope": "user", "installPath": "`+m.root+`/1.2.3"}]}}`)
		}, broken + "it finds no installed version to run: <root>/record.json has no user entries for " + doctorOutsideID + sleeps +
			". Fix: claude plugin install " + doctorOutsideID, 1},
	}
	doctorOutsideBoth(t, func(t *testing.T, m *doctorOutsideMachine) {
		for _, c := range cases {
			m.reset(t)
			c.set(t, m)
			if got, code := m.run(t, c.desk); got != c.want || code != c.code {
				t.Errorf("%s: exit %d and\n%s\nwant %d and\n%s", c.name, code, got, c.code, c.want)
			}
		}
	})
}

// If the line took the version from the job file, or kept the one of the install, this goes red.
func TestDoctorOutsideVersion(t *testing.T) {
	doctorOutsideBoth(t, func(t *testing.T, m *doctorOutsideMachine) {
		m.install(t, time.Hour)
		m.ran(t, 3*time.Minute)
		m.version(t, "1.3.0")
		if got, code := m.run(t, doctorOutsideDesktop{loaded: true}); code != 0 || !strings.Contains(got, ", runs 1.3.0, the installed one") {
			t.Errorf("exit %d and %q; want 0 and the version 1.3.0", code, got)
		}
	})
}

// If a folder whose name only starts as a protected one's does counts as protected, or one of them, or a
// link into one, is left out, this goes red. Linux protects none. The list is read from its usual place.
func TestDoctorOutsideProtected(t *testing.T) {
	doctorOutsideBoth(t, func(t *testing.T, m *doctorOutsideMachine) {
		initMust(t, os.Unsetenv("SWARM_PROJECTS")) // doctorOutsideNew's Setenv puts it back
		initMust(t, os.MkdirAll(m.home+"/Documents/real", 0o755))
		initMust(t, os.Symlink(m.home+"/Documents/real", m.home+"/link"))
		in := []string{"~/Desktop/p", "~/Documents/p", "~/Downloads/p", "~/Library/Mobile Documents/p", "~/Library/CloudStorage/p", "/Volumes/d/p", "~/link"}
		out := []string{"~/Documents2/p", "~/work/p", "/w/Documents/p", "/Volumes2/p"}
		m.write(t, "home/.swarm/projects", strings.ReplaceAll(strings.Join(append(out, in...), "\n"), "~", m.home)+"\n")
		want := doctorOutsideNone
		for _, p := range in {
			if m.mac {
				want += ". It does not check " + strings.Replace(p, "~", "<root>/home", 1) + ", which is in a folder macOS protects"
			}
		}
		if got, _ := m.run(t, doctorOutsideDesktop{}); got != want {
			t.Errorf("got\n%s\nwant\n%s", got, want)
		}
	})
}

// If doctor does not read the user's linger file, or says of one that is there that a logout stops the
// check, this goes red.
func TestDoctorOutsideLinger(t *testing.T) {
	m := doctorOutsideNew(t, false)
	if got, _ := m.run(t, doctorOutsideDesktop{}); got != doctorOutsideNone {
		t.Errorf("with a linger file: %q, want %q", got, doctorOutsideNone)
	}
	initMust(t, os.Remove(m.root+"/linger/"+doctorOutsideUser))
	if got, _ := m.run(t, doctorOutsideDesktop{}); got != doctorOutsideNone+doctorOutsideLogoutLine {
		t.Errorf("with no linger file: %q, want %q", got, doctorOutsideNone+doctorOutsideLogoutLine)
	}
}

// If doctor judged the job by the list this shell names, and not the one the job was installed with, a job
// that checks nothing would read as ok, and this goes red.
func TestDoctorOutsideReadsTheJobsList(t *testing.T) {
	doctorOutsideBoth(t, func(t *testing.T, m *doctorOutsideMachine) {
		m.install(t, time.Hour)
		m.ran(t, 3*time.Minute, "/w/a: gone", "/w/b: gone")
		m.write(t, "other", "/w/c\n")
		t.Setenv("SWARM_PROJECTS", m.root+"/other")
		if got, _ := m.run(t, doctorOutsideDesktop{loaded: true}); !strings.Contains(got, ". The last run could check no project. ") {
			t.Errorf("%q; want it to say that no project could be checked", got)
		}
	})
}

// If _outside-run worded its lines or its times in a way that doctor does not read, a run that checked nothing
// would read as ok, and this goes red. The real entry writes the file here, over two folders that are not there.
func TestDoctorOutsideReadsARealRun(t *testing.T) {
	m := doctorOutsideNew(t, desktop.Desktop{}.Launchd())
	m.now = time.Now()
	m.install(t, time.Hour)
	m.write(t, "projects", m.root+"/a\n"+m.root+"/b\n")
	got := runFunc(t, handoff(), "", func(c *call) int {
		c.store = store.Files{}
		return outsideRun(c, outsideRunBounds)
	}, doctorOutsideID, m.root+"/record.json")
	if got.code != 0 {
		t.Fatalf("_outside-run exits %d: %s", got.code, got.stderr)
	}
	m.now = time.Now()
	line, _ := m.run(t, doctorOutsideDesktop{loaded: true})
	for _, want := range []string{"not confirmed: outside check: installed, last ran 1 min ago, ", ". The last run could check no project. ",
		". The last run could not check: <root>/a: gone: no such folder; <root>/b: gone: no such folder"} {
		if !strings.Contains(line, want) {
			t.Errorf("%q does not hold %q", line, want)
		}
	}
}

// If a project that the last run could not read is left out, or one of them makes the whole check doubtful,
// this goes red.
func TestDoctorOutsideMissed(t *testing.T) {
	m := doctorOutsideNew(t, true)
	m.install(t, time.Hour)
	m.ran(t, 3*time.Minute, "/w/b: could not be read: permission denied")
	got, _ := m.run(t, doctorOutsideDesktop{loaded: true})
	if !strings.HasPrefix(got, "ok: ") || !strings.HasSuffix(got, ". The last run could not check: /w/b: could not be read: permission denied") {
		t.Errorf("%q; want an ok line that ends with /w/b and why", got)
	}
}

// If doctor asks the scheduler when there is no job file, or does not ask it once there is one, this goes
// red. It runs the real adapter with stubs that leave a file when they run.
func TestDoctorOutsideAsksOnlyWithAJob(t *testing.T) {
	doctorOutsideBoth(t, func(t *testing.T, m *doctorOutsideMachine) {
		system := map[bool]string{true: "darwin", false: "linux"}[m.mac]
		for _, name := range []string{"launchctl", "systemctl"} {
			writeExecutable(t, filepath.Join(m.root, "bin", name), "#!/bin/sh\n: > '"+m.root+"/asked'\necho active\n")
		}
		real := desktop.Desktop{OS: system, Getenv: func(string) string { return "" }}
		if got, _ := m.run(t, real); got != doctorOutsideNone {
			t.Errorf("with no job file: %q, want %q", got, doctorOutsideNone)
		}
		if _, err := os.Stat(m.root + "/asked"); err == nil {
			t.Error("with no job file the scheduler was asked")
		}
		m.install(t, time.Hour)
		m.ran(t, 3*time.Minute)
		if got, _ := m.run(t, real); !strings.HasPrefix(got, "ok: outside check: installed, ") {
			t.Errorf("with a job the scheduler holds: %q, want ok", got)
		}
		if _, err := os.Stat(m.root + "/asked"); err != nil {
			t.Errorf("with a job file the scheduler was not asked: %v", err)
		}
	})
}
