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
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// doctorNotifyAsks starts the line doctor prints after it sent a test.
const doctorNotifyAsks = "not confirmed: notification: a test was sent, and only the user can say whether it showed. Ask them."

// doctorNotifyDesktop is a desktop that keeps each notification it takes, and gives err for it. The
// embedded interface is nil, so a call to any other method panics.
type doctorNotifyDesktop struct {
	iface.Desktop
	posts []string
	err   error
}

func (d *doctorNotifyDesktop) Hidden() string { return "" }
func (d *doctorNotifyDesktop) Notify(title, text string) error {
	d.posts = append(d.posts, title+"|"+text)
	return d.err
}

// doctorNotifyProject is a project on a machine where no check is missing, at a fixed time.
type doctorNotifyProject struct {
	dir   string // the project, with no .swarm/ yet
	quiet string // quiet_hours
	now   time.Time
	env   map[string]string // what the notification's check reads
}

func doctorNotifyNew(t *testing.T) *doctorNotifyProject {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	initMust(t, err)
	p := &doctorNotifyProject{dir: root + "/proj", now: time.Date(2027, 1, 1, 23, 30, 0, 0, time.FixedZone("west", -3600)), env: map[string]string{}}
	for _, d := range []string{"bin", "proj", "home"} {
		initMust(t, os.MkdirAll(filepath.Join(root, d), 0o755))
	}
	const git = "#!/bin/sh\ncase \"$*\" in *get-url*) echo https://github.com/o/r.git ;; *) printf '%s\\n' \"$DOCTOR_TOP\" g g ;; esac\n"
	for name, body := range map[string]string{"claude": "", "gh": "", "sha256sum": "", "bash": "", "herdr": "echo 'herdr 0.9.5'\n", "git": git} {
		if name != "git" {
			body = "#!/bin/sh\n" + body
		}
		writeExecutable(t, filepath.Join(root, "bin", name), body)
	}
	initMust(t, os.WriteFile(root+"/home/.claude.json", []byte(`{"projects": {"`+p.dir+`": {"hasTrustDialogAccepted": true}}}`), 0o644))
	for k, v := range map[string]string{envPath: root + "/bin", envHerdr: "1", envClaudeConfig: root + "/home", envUserHome: root + "/home", "DOCTOR_TOP": p.dir} {
		t.Setenv(k, v)
	}
	return p
}

// run runs doctor with args in the project.
func (p *doctorNotifyProject) run(t *testing.T, desk iface.Desktop, args ...string) result {
	t.Helper()
	env := append(handoff(), envProject+"="+p.dir, "SWARMDEV_CFG_codex=off", "SWARMDEV_CFG_merge=human", "SWARMDEV_CFG_quiet_hours="+p.quiet)
	return runFunc(t, env, "", func(c *call) int {
		return doctorCmd(c, doctorDeps{host: gh.Host{}, repo: git.Repo{}, runner: herdr.Runner{}, desktop: desk,
			getenv: func(name string) string { return p.env[name] }, now: func() time.Time { return p.now }})
	}, args...)
}

// file is a file of the project, "" when it has none.
func (p *doctorNotifyProject) file(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(p.dir, name))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return string(b)
}

// words writes the user's words to a file outside the project and gives its path.
func (p *doctorNotifyProject) words(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(filepath.Dir(p.dir), "words.txt")
	initMust(t, os.WriteFile(path, []byte(text), 0o644))
	return path
}

// doctorNotifyLine is doctor's last line.
func doctorNotifyLine(r result) string {
	lines := strings.Split(strings.TrimSuffix(r.stdout, "\n"), "\n")
	return lines[len(lines)-1]
}

// doctorLineOf is doctor's line on the check name, "" when it printed none.
func doctorLineOf(r result, name string) string {
	for line := range strings.Lines(r.stdout) {
		if strings.Contains(line, ": "+name+": ") {
			return strings.TrimSuffix(line, "\n")
		}
	}
	return ""
}

// If doctor prints ok after a test that only exited 0, fails on a test not confirmed yet, sends none or two,
// or does not record the test, this goes red. So does a failed test recorded as sent, or its reason dropped
// or spread over two lines. The project has no .swarm/ yet, as before init.
func TestDoctorNotifySends(t *testing.T) {
	p := doctorNotifyNew(t)
	failing := &doctorNotifyDesktop{err: errors.New("osascript: exit status 1:\nnot allowed")}
	got := p.run(t, failing)
	if want := "not confirmed: notification: the test could not be sent: osascript: exit status 1: not allowed"; got.code != 0 || doctorNotifyLine(got) != want {
		t.Errorf("a test that failed: exit %d and %q; want 0 and %q; stderr %q", got.code, doctorNotifyLine(got), want, got.stderr)
	}
	if rec := p.file(t, ".swarm/notified.tsv"); rec != "" {
		t.Errorf("a test that failed is recorded: %q", rec)
	}
	desk := &doctorNotifyDesktop{}
	got = p.run(t, desk)
	if got.code != 0 || !strings.HasPrefix(doctorNotifyLine(got), doctorNotifyAsks) {
		t.Errorf("exit %d and %q; want 0 and a line that starts %q; all of it:\n%s", got.code, doctorNotifyLine(got), doctorNotifyAsks, got.stdout)
	}
	if len(desk.posts) != 1 || !strings.HasPrefix(desk.posts[0], "swarm-dev: test notification|proj: ") {
		t.Errorf("posts %q; want one test that names the project", desk.posts)
	}
	if rec, want := p.file(t, ".swarm/notified.tsv"), "test\t2027-01-02T00:30:00Z\n"; rec != want {
		t.Errorf("notified.tsv holds %q, want %q", rec, want)
	}
	if log := p.file(t, ".swarm/events.tsv"); log != "" {
		t.Errorf("a plain doctor logged %q, want nothing", log)
	}
}

// If a machine that shows no notification fails doctor, gets a test, or its line does not say that the user
// gets only the list and why, this goes red. So does a line that says so of the machine when only this
// session hides notifications. It runs the real adapter, with a notify-send that leaves a file when it runs.
func TestDoctorNotifyHidden(t *testing.T) {
	const only = "ok: notification: this machine shows none (%), so you get only the list: swarm.sh waits"
	const session = "ok: notification: not checked (%)"
	for _, c := range []struct {
		name, form, why string
		env             map[string]string
		noProgram       bool
	}{
		{name: "over SSH", form: only, why: "this session is over SSH (SSH_CONNECTION is set)", env: map[string]string{"SSH_CONNECTION": "x", "DISPLAY": ":0"}},
		{name: "no notify-send", form: only, why: "there is no notify-send on PATH", env: map[string]string{"DISPLAY": ":0"}, noProgram: true},
		{name: "no desktop", form: only, why: "there is no desktop session (neither DISPLAY nor WAYLAND_DISPLAY is set)"},
		{name: "an agent's session", form: session, why: "this is an agent's session (SWARM_AGENT is set)", env: map[string]string{"SWARM_AGENT": "b"}},
		{name: "what an agent runs", form: session, why: "this is an agent's session (SWARM_GH_CALLER is set)", env: map[string]string{"SWARM_GH_CALLER": "b"}},
		{name: "codex's sandbox", form: session, why: "this is codex's sandbox (CODEX_SANDBOX is set)", env: map[string]string{"CODEX_SANDBOX": "seatbelt"}},
		{name: "turned off", form: session, why: "SWARM_NOTIFY is off", env: map[string]string{"SWARM_NOTIFY": "off"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := doctorNotifyNew(t)
			if c.env != nil {
				p.env = c.env
			}
			posted := filepath.Join(p.dir, "posted")
			if !c.noProgram {
				writeExecutable(t, filepath.Join(filepath.Dir(p.dir), "bin", "notify-send"), "#!/bin/sh\n: > '"+posted+"'\n")
			}
			got := p.run(t, desktop.Desktop{OS: "linux", Getenv: func(name string) string { return p.env[name] }})
			if want := strings.Replace(c.form, "%", c.why, 1); got.code != 0 || doctorNotifyLine(got) != want {
				t.Errorf("exit %d and %q; want 0 and %q", got.code, doctorNotifyLine(got), want)
			}
			if _, err := os.Stat(posted); err == nil || p.file(t, ".swarm/notified.tsv") != "" {
				t.Errorf("a test was sent (%v) or recorded (%q); want neither", err == nil, p.file(t, ".swarm/notified.tsv"))
			}
		})
	}
}

// If the yes keeps its row and drops its log line, or the reverse, or the next doctor sends a test again or
// loses the date in this machine's zone, this goes red.
func TestDoctorNotifyYes(t *testing.T) {
	p, desk := doctorNotifyNew(t), &doctorNotifyDesktop{}
	p.run(t, desk)
	got := p.run(t, desk, "--asked-file", p.words(t, "yes,\nI saw it"))
	if want := "doctor: recorded that the user saw the test notification, so doctor sends no more in this project\n"; got.code != 0 || got.stdout != want || got.stderr != "" {
		t.Errorf("the yes: exit %d, stdout %q, stderr %q; want 0, %q and nothing", got.code, got.stdout, got.stderr, want)
	}
	log := p.file(t, ".swarm/events.tsv")
	if fields := strings.Split(log, "\t"); strings.Count(log, "\n") != 1 || len(fields) != 5 || fields[1] != "doctor" || fields[2] != "-" ||
		!strings.HasPrefix(fields[4], "confirmed ~~ asked=yes%2C+I+saw+it") {
		t.Errorf("events.tsv holds %q; want one doctor line, confirmed, with the words in asked=", log)
	}
	p.now = p.now.AddDate(0, 0, 3)
	got = p.run(t, desk)
	if want := "ok: notification: you said on 2027-01-01 that you saw the test"; got.code != 0 || doctorNotifyLine(got) != want {
		t.Errorf("after the yes: exit %d and %q; want 0 and %q", got.code, doctorNotifyLine(got), want)
	}
	if len(desk.posts) != 1 {
		t.Errorf("%d tests were sent, want the first alone: %q", len(desk.posts), desk.posts)
	}
}

// If an agent's session, a file with no words, one that is not there, or a project where no test was sent
// gets its yes recorded or logged, this goes red.
func TestDoctorNotifyYesRefused(t *testing.T) {
	const agent = "doctor: an agent's session cannot record the user's yes, only the lead's can (SWARM_AGENT or SWARM_GH_CALLER is set)"
	for _, c := range []struct {
		name, words string
		env         map[string]string
		noTest      bool
		missing     bool
		want        string // <file> is the words' file
	}{
		{name: "an agent", words: "yes", env: map[string]string{"SWARM_AGENT": "b"}, want: agent},
		{name: "what an agent runs", words: "yes", env: map[string]string{"SWARM_GH_CALLER": "b"}, want: agent},
		{name: "no words", words: " \n ~~ \n", want: "doctor: --asked-file: <file> holds no words once tabs, newlines and the field separator are taken out"},
		{name: "no file", missing: true, want: "doctor: --asked-file: cannot read <file>: no such file or directory"},
		{name: "no test sent", words: "yes", noTest: true,
			want: "doctor: no test notification was sent in this project, so there is no yes to record: run swarm.sh doctor first"},
	} {
		t.Run(c.name, func(t *testing.T) {
			p, desk := doctorNotifyNew(t), &doctorNotifyDesktop{}
			if !c.noTest {
				p.run(t, desk)
			}
			before, file := p.file(t, ".swarm/notified.tsv"), p.words(t, c.words)
			if c.missing {
				initMust(t, os.Remove(file))
			}
			p.env = c.env
			got := p.run(t, desk, "--asked-file", file)
			if want := "swarm: " + strings.ReplaceAll(c.want, "<file>", file) + "\n"; got.code != 1 || got.stdout != "" || got.stderr != want {
				t.Errorf("exit %d, stdout %q, stderr %q; want 1, nothing and %q", got.code, got.stdout, got.stderr, want)
			}
			if after, log := p.file(t, ".swarm/notified.tsv"), p.file(t, ".swarm/events.tsv"); after != before || log != "" {
				t.Errorf("notified.tsv went from %q to %q, and events.tsv holds %q; want no change and nothing", before, after, log)
			}
		})
	}
}

// If doctor sends or records a test in quiet hours, does not say when they end, or fails for them, this goes
// red. Outside them it sends one, so the hours are read at the run's own time.
func TestDoctorNotifyQuiet(t *testing.T) {
	p, desk := doctorNotifyNew(t), &doctorNotifyDesktop{}
	p.quiet = "22:00-07:15"
	got := p.run(t, desk)
	if want := "not confirmed: notification: quiet hours until 07:15, so no test was sent"; got.code != 0 || doctorNotifyLine(got) != want {
		t.Errorf("in quiet hours: exit %d and %q; want 0 and %q", got.code, doctorNotifyLine(got), want)
	}
	if rec := p.file(t, ".swarm/notified.tsv"); len(desk.posts) != 0 || rec != "" {
		t.Errorf("in quiet hours: posts %q and the record %q; want neither", desk.posts, rec)
	}
	p.now = p.now.Add(8 * time.Hour) // 07:30
	if got = p.run(t, desk); len(desk.posts) != 1 || !strings.HasPrefix(doctorNotifyLine(got), doctorNotifyAsks) {
		t.Errorf("after them: posts %q and %q; want one and a line that starts %q", desk.posts, doctorNotifyLine(got), doctorNotifyAsks)
	}
}
