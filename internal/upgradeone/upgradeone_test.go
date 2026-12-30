package upgradeone

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/resumestart"
	"github.com/redscaresu/swarm-dev/internal/startenv"
)

// The process-info answers a scene's Info gives, one a call, the last repeated.
const (
	infoFound   = "found"   // a claude with --model opus and the --resume it ran with
	infoNone    = "none"    // no claude in the pane: it exited
	infoControl = "control" // a claude with a control character in a flag
	infoQuote   = "quote"   // a claude with an apostrophe in a flag, which herdr refuses
	infoError   = "error"   // herdr's process-info failed
)

// The herdr lists a scene's List gives.
const (
	listSession = `{"result":{"agents":[{"pane_id":"w:1","agent_session":{"value":"s-1"}}]}}`
	listOnce    = `{"result":{"agents":[{"pane_id":"w:1"}]}}`
	listTwice   = `{"result":{"agents":[{"pane_id":"w:1"},{"pane_id":"w:1"}]}}`
	listOther   = `{"result":{"agents":[{"pane_id":"w:2"}]}}`
)

// The lines a scene's tests look for.
const (
	resumeHint = "not started again; if pane w:1 shows a shell, claude --resume s-1, run in /w, brings the session back"
	freshHint  = "not started again; swarm.sh restart s starts a fresh builder for it once pane w:1 is closed"
	newPath    = "/new/bin:/usr/bin"
)

var infoAnswers = map[string]string{
	infoFound:   `{"result":{"process_info":{"foreground_processes":[{"argv":["claude","--model","opus","--resume","old-1"],"cwd":"/w"}]}}}`,
	infoNone:    `{"result":{"process_info":{"foreground_processes":[]}}}`,
	infoControl: `{"result":{"process_info":{"foreground_processes":[{"argv":["claude","--x","a\u0001b"],"cwd":"/w"}]}}}`,
	infoQuote:   `{"result":{"process_info":{"foreground_processes":[{"argv":["claude","--x","it's"],"cwd":"/w"}]}}}`,
}

// scene is one agent's restart over fakes: a fake clock, herdr's answers, and every call logged in order.
type scene struct {
	t      *testing.T
	dir    string
	now    time.Time
	log    []string
	stderr strings.Builder

	states []string // State's answers, the last repeated
	infos  []string // Info's answers, the last repeated
	list   string   // List's answer, "" for a failed read

	story     bool   // Fresh.Story finds story s
	checkErr  error  // Fresh.Check's refusal
	envErr    error  // Env's refusal
	reportErr error  // ReportAgent's failure
	deliverEr error  // Deliver's failure
	fileErr   error  // ResumeFile's failure
	endErr    error  // Fresh.End's failure
	cleanOut  string // what herdr pane run prints as it fails, "" for a run that works
	startOut  string // what herdr agent start prints as it fails, "" for a start that works
	wrapper   string
}

func newScene(t *testing.T) *scene {
	t.Helper()
	return &scene{t: t, dir: t.TempDir(), now: time.UnixMilli(1_000_000_000_000), states: []string{"idle"},
		infos: []string{infoFound, infoNone}, list: listSession}
}

func (s *scene) logf(format string, a ...any) { s.log = append(s.log, fmt.Sprintf(format, a...)) }

// next is the answer at call i of answers, the last repeated.
func next(answers []string, i *int) string {
	a := answers[min(*i, len(answers)-1)]
	*i++
	return a
}

// write makes path under the scene's folder hold text.
func (s *scene) write(path, text string) {
	s.t.Helper()
	p := filepath.Join(s.dir, path)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		s.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		s.t.Fatal(err)
	}
}

// deps is the scene's Deps.
func (s *scene) deps() Deps {
	var st, in int
	h := fakeHerdr{s}
	versions := filepath.Join(s.dir, "versions")
	return Deps{
		Store: store.Files{}, AgentsLog: filepath.Join(s.dir, "agents.tsv"), ResumeDir: filepath.Join(s.dir, "resume"),
		Binary: "/plugin/2/swarm", VersionsDir: versions, Home: "/plugin/2", Stderr: &s.stderr,
		Now:    func() time.Time { return s.now },
		Nap:    func(sec float64) error { s.now = s.now.Add(time.Duration(sec * float64(time.Second))); return nil },
		Scaled: func(sec float64) (time.Duration, error) { return time.Duration(sec * float64(time.Second)), nil },
		List: func() ([]byte, error) {
			if s.list == "" {
				return nil, errors.New("herdr failed")
			}
			return []byte(s.list), nil
		},
		Info: func(string) ([]byte, error) {
			a := next(s.infos, &in)
			if a == infoError {
				return nil, errors.New("herdr failed")
			}
			return []byte(infoAnswers[a]), nil
		},
		Keys: func(pane string) { s.logf("keys %s", pane) },
		Wait: func(pane string, ms int64) {
			s.logf("wait %s %d", pane, ms)
			s.now = s.now.Add(time.Duration(ms) * time.Millisecond)
		},
		State: func(string, string) string { return next(s.states, &st) },
		Version: func(name string) string {
			if b, err := os.ReadFile(filepath.Join(versions, name)); err == nil {
				return strings.TrimRight(string(b), "\n")
			}
			return "v1"
		},
		Path: func() string { return newPath },
		Env:  func(string, string) (string, error) { return "FOO", s.envErr },
		Fresh: Fresh{
			Story: func(string) (string, bool) { return "s", s.story },
			Check: func(slug string) error { s.logf("check %s", slug); return s.checkErr },
			End: func(a Agent, slug, path, version string) error {
				s.logf("end %s %s %s %s %s", a.Name, a.Pane, slug, path, version)
				return s.endErr
			},
		},
		ResumeFile: func(name, key, names string, argv []string) error {
			s.logf("resume-file %s %s %s %s", name, key, names, strings.Join(argv, " "))
			return s.fileErr
		},
		Clean:   startenv.Deps{Store: store.Files{}, Shells: h, Panes: noPanes{}, Nap: func(float64) {}},
		Start:   startenv.Start{Pid: "7", Project: s.dir, Shell: "/bin/zsh -f", Env: []string{"PATH=/usr/bin", "HOME=/h", "SWARM_RESUME=stale"}},
		Resume:  resumestart.Deps{Starts: h, Panes: noPanes{}, Nap: func(float64) error { return nil }, Now: func() time.Time { return s.now }, Warn: func(l string) { s.logf("warn %s", l) }},
		Deliver: func(name, pane, text string) error { s.logf("deliver %s %s %s", name, pane, text); return s.deliverEr },
		Hint:    func(name, hint string) { s.logf("hint %s %s", name, hint) },
		Moved: func(name, line string) {
			_, err := os.Stat(filepath.Join(versions, name))
			s.logf("moved %s (version file there: %t)", line, err == nil)
		},
	}
}

// fakeHerdr is herdr's starts and pane shell for a scene.
type fakeHerdr struct{ s *scene }

func (h fakeHerdr) AgentStart(a iface.AgentStartArgs) iface.HerdrCall {
	h.s.logf("start %s %s %d %s", a.Name, a.Pane, a.Timeout.Milliseconds(), strings.Join(a.Args, " "))
	return herdrFails(h.s.startOut)
}

func (h fakeHerdr) ReportAgent(pane string, r iface.AgentReport) iface.HerdrCall {
	h.s.logf("report %s %s", pane, r.Session)
	if h.s.reportErr != nil {
		return iface.HerdrCall{Exit: 1, Err: h.s.reportErr}
	}
	return iface.HerdrCall{}
}

// PaneRun keeps the launch wrapper the line runs, which CleanEnv removes once the shell took it.
func (h fakeHerdr) PaneRun(pane, line string) iface.HerdrCall {
	w := strings.Fields(line)
	b, err := os.ReadFile(strings.Trim(w[len(w)-1], "'"))
	if err != nil {
		h.s.t.Fatal(err)
	}
	h.s.wrapper = string(b)
	h.s.logf("clean-env %s", pane)
	return herdrFails(h.s.cleanOut)
}

// herdrFails is a herdr run that printed out on stderr and exited 1, or one that worked when out is "".
func herdrFails(out string) iface.HerdrCall {
	if out == "" {
		return iface.HerdrCall{}
	}
	return iface.HerdrCall{Stderr: out + "\n", Exit: 1, Err: errors.New("exit status 1")}
}

func (h fakeHerdr) PaneWaitOutput(string, string, time.Duration) iface.HerdrCall {
	return iface.HerdrCall{}
}

// noPanes is a herdr that must close no pane: any call panics.
type noPanes struct{ iface.Panes }

var agentA = Agent{Name: "a", Pane: "w:1", Role: "build"}

// one runs One for agent a with a wait of 30 s.
func (s *scene) one() Outcome { return s.deps().One(agentA, "FOO", "v2", s.now.Add(30*time.Second)) }

// restart runs Restart for agent a with a wait of 30 s.
func (s *scene) restart() (Result, string) {
	return s.deps().Restart(agentA, "v2", s.now.Add(30*time.Second), "")
}

// count is how many logged calls start with prefix.
func (s *scene) count(prefix string) int {
	n := 0
	for _, l := range s.log {
		if strings.HasPrefix(l, prefix) {
			n++
		}
	}
	return n
}

// at is the index of the first logged call that starts with prefix, -1 for none.
func (s *scene) at(prefix string) int {
	return slices.IndexFunc(s.log, func(l string) bool { return strings.HasPrefix(l, prefix) })
}

func eq[T comparable](t *testing.T, what string, want, got T) {
	t.Helper()
	if got != want {
		t.Errorf("%s: want %#v, got %#v", what, want, got)
	}
}

// noKey fails t when s sent a key.
func (s *scene) noKey() {
	s.t.Helper()
	if n := s.count("keys "); n != 0 {
		s.t.Errorf("want no key sent, got %d: %q", n, s.log)
	}
}

func TestOneBusyAtTheEnd(t *testing.T) {
	s := newScene(t)
	s.states = []string{"busy"}
	o := s.one()
	eq(t, "why", "a: still busy at the end of the wait, left on v1", o.Why)
	eq(t, "busy", true, o.Busy)
	eq(t, "waits", 1, s.count("wait w:1 30000"))
	s.noKey()
	s = newScene(t)
	s.states = []string{"busy"}
	r, why := s.restart()
	eq(t, "restart", Busy, r)
	eq(t, "restart's why", "", why)
}

func TestOneGone(t *testing.T) {
	s := newScene(t)
	s.states = []string{"gone"}
	o := s.one()
	eq(t, "why", "a: its Claude session is gone, so it is not restarted; left on v1", o.Why)
	eq(t, "closing", true, o.Closing)
	s.noKey()
	s = newScene(t)
	s.states = []string{"gone"}
	r, _ := s.restart()
	eq(t, "restart", Closing, r)
}

func TestOneUnknownWaitsThenIdle(t *testing.T) {
	s := newScene(t)
	s.states = []string{"unknown", "idle"}
	o := s.one()
	eq(t, "why", "", o.Why)
	eq(t, "waits", 1, s.count("wait w:1 "))
}

// A herdr list that names the pane with no session resumes agents.tsv's, followed to where a /clear
// moved it, and says which; the resume files stay named for agents.tsv's id.
func TestOneRecordedSession(t *testing.T) {
	for _, c := range []struct{ name, argv, session, line string }{
		{"moved by a clear", "python3\n-I\n%s/resume/r-1.py\nclaude\n--resume\nc-2\n", "c-2",
			"swarm: a: herdr lists no session for it; resuming c-2, which a /clear moved agents.tsv's r-1 to\n"},
		{"as recorded", "", "r-1", "swarm: a: herdr lists no session for it; resuming r-1, the one agents.tsv recorded\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := newScene(t)
			s.list = listOnce
			s.write("agents.tsv", "t\tbuild\ta\tclaude\tw:1\t/w\tr-1\n")
			if c.argv != "" {
				s.write("resume/r-1.argv", fmt.Sprintf(c.argv, s.dir))
			}
			o := s.one()
			eq(t, "why", "", o.Why)
			eq(t, "stderr", c.line, s.stderr.String())
			eq(t, "resume file", 1, s.count("resume-file a r-1 FOO env /plugin/2/swarm _restore "+s.dir+"/resume/r-1.restore claude --resume "+c.session+" --model opus"))
			eq(t, "start", 1, s.count("start a w:1 60000 --resume "+c.session+" --model opus"))
			eq(t, "report", 1, s.count("report w:1 "+c.session))
			if line := "export SWARM_RESUME=" + agentenv.Quote(s.dir+"/resume/r-1.argv") + "\n"; !strings.Contains(s.wrapper, line) {
				t.Errorf("want the launch wrapper to hold %q, the file a later /clear moves, got %q", line, s.wrapper)
			}
		})
	}
}

// With no session from herdr, only a list that names the pane once goes on to agents.tsv's.
func TestOneNoSessionFromHerdr(t *testing.T) {
	for _, list := range []string{"", listTwice, listOther, `{"result":{"agents":[1]}}`} {
		s := newScene(t)
		s.list = list
		s.write("agents.tsv", "t\tbuild\ta\tclaude\tw:1\t/w\tr-1\n")
		o := s.one()
		eq(t, "why for "+list, "a: herdr gives no session for it, so it cannot be resumed; left on v1", o.Why)
		s.noKey()
		eq(t, "starts for "+list, 0, s.count("start "))
	}
}

func TestOneNoSessionNoStory(t *testing.T) {
	s := newScene(t)
	s.list = listOnce
	o := s.one()
	eq(t, "why", "a: neither herdr nor agents.tsv gives a session for it, so it cannot be resumed, and it builds no one story on the board, so it cannot be started fresh; left on v1", o.Why)
	eq(t, "checks", 0, s.count("check "))
	s.noKey()
}

func TestOneFreshCheckRefused(t *testing.T) {
	s := newScene(t)
	s.list, s.story, s.checkErr = listOnce, true, errors.New("restart: s is held")
	o := s.one()
	eq(t, "why", "a: no session to resume, and swarm.sh restart s refuses a fresh start (restart: s is held), so it is not stopped; left on v1", o.Why)
	eq(t, "hint", "", o.Hint)
	s.noKey()
	eq(t, "stderr", "swarm: "+o.Why+"\n", s.stderr.String())
}

// The fresh path writes no resume file, sets the fresh hint before the first key, and hands over to
// Fresh.End once claude has exited; Restart then tells it nothing.
func TestOneFresh(t *testing.T) {
	s := newScene(t)
	s.list, s.story = listOnce, true
	r, why := s.restart()
	eq(t, "restart", Moved, r)
	eq(t, "why", "", why)
	eq(t, "resume files", 0, s.count("resume-file "))
	eq(t, "tells", 0, s.count("deliver "))
	eq(t, "starts", 0, s.count("start "))
	hint, keys, end := s.at("hint a "+freshHint), s.at("keys "), s.at("end a w:1 s "+newPath+" v2")
	if hint < 0 || keys < hint || end < keys {
		t.Errorf("want the fresh hint, then a key, then Fresh.End, got %q", s.log)
	}
	eq(t, "hint cleared last", "hint a ", s.log[len(s.log)-1])
}

func TestOneFlags(t *testing.T) {
	for _, c := range []struct{ info, why string }{
		{infoControl, "a: a flag of its claude holds a control character, which herdr refuses in a resume command; left on v1"},
		{infoError, "a: herdr pane process-info could not be read, so it is left as it is, on v1"},
		{infoNone, "a: no claude in pane w:1 (herdr pane process-info), left on v1"},
	} {
		s := newScene(t)
		s.infos = []string{c.info}
		o := s.one()
		eq(t, "why for "+c.info, c.why, o.Why)
		s.noKey()
		eq(t, "resume files for "+c.info, 0, s.count("resume-file "))
	}
}

func TestOneResumeRefused(t *testing.T) {
	s := newScene(t)
	s.infos = []string{infoQuote}
	o := s.one()
	eq(t, "why", "a: herdr would refuse its resume command (--x it's has an apostrophe), left on v1", o.Why)
	s.noKey()
}

// With less than a round left before the halt, no key is sent and no resume file written.
func TestOneNearTheHalt(t *testing.T) {
	s := newScene(t)
	d := s.deps()
	d.Halt = s.now.Add(59 * time.Second)
	o := d.One(agentA, "FOO", "v2", s.now.Add(30*time.Second))
	eq(t, "why", "a: too near the end of the run to restart it, left on v1", o.Why)
	s.noKey()
	eq(t, "resume files", 0, s.count("resume-file "))
}

// A halt a round away passes the check, and the start's --timeout is the time left to it, under 60 s.
func TestOneStartTimeoutToTheHalt(t *testing.T) {
	s := newScene(t)
	d := s.deps()
	d.Halt = s.now.Add(60 * time.Second)
	o := d.One(agentA, "FOO", "v2", s.now.Add(30*time.Second))
	eq(t, "why", "", o.Why)
	eq(t, "start", 1, s.count("start a w:1 59000 --resume s-1 --model opus"))
}

// A claude that never exits is sent the pair three times, then left with the hint, written before the
// first key.
func TestOneClaudeNeverExits(t *testing.T) {
	s := newScene(t)
	s.infos = []string{infoFound}
	o := s.one()
	eq(t, "why", "a: claude did not exit on ctrl+c, left on v1", o.Why)
	eq(t, "hint", resumeHint, o.Hint)
	eq(t, "keys", 3, s.count("keys w:1"))
	if h, k := s.at("hint a "+resumeHint), s.at("keys "); h < 0 || k < h {
		t.Errorf("want the hint before the first key, got %q", s.log)
	}
	eq(t, "stderr", "swarm: a: claude did not exit on ctrl+c, left on v1\nswarm: a: "+resumeHint+"\n", s.stderr.String())
	eq(t, "starts", 0, s.count("start "))
	s = newScene(t)
	s.infos = []string{infoFound}
	r, why := s.restart()
	eq(t, "restart", Left, r)
	eq(t, "restart's why", "claude did not exit on ctrl+c; "+resumeHint, why)
}

func TestOneUnreadAfterTheKey(t *testing.T) {
	s := newScene(t)
	s.infos = []string{infoFound, infoError}
	o := s.one()
	eq(t, "why", "a: herdr pane process-info could not be read after the ctrl+c, so whether claude exited is not known", o.Why)
	eq(t, "hint", resumeHint, o.Hint)
	eq(t, "keys", 1, s.count("keys w:1"))
}

// The resume path: the resume file, the hint, the keys, then CleanEnv with the new PATH and
// SWARM_RESUME, the start and its report, and the hint cleared.
func TestOneResumes(t *testing.T) {
	s := newScene(t)
	o := s.one()
	eq(t, "outcome", Outcome{}, o)
	want := []string{
		"resume-file a s-1 FOO env /plugin/2/swarm _restore " + s.dir + "/resume/s-1.restore claude --resume s-1 --model opus",
		"hint a " + resumeHint, "keys w:1", "clean-env w:1", "start a w:1 60000 --resume s-1 --model opus",
		"report w:1 s-1", "hint a ",
	}
	eq(t, "calls", strings.Join(want, "\n"), strings.Join(s.log, "\n"))
	for _, line := range []string{"export PATH=" + agentenv.Quote(newPath) + "\n",
		"export SWARM_RESUME=" + agentenv.Quote(s.dir+"/resume/s-1.argv") + "\n"} {
		if !strings.Contains(s.wrapper, line) {
			t.Errorf("want the launch wrapper to hold %q, got %q", line, s.wrapper)
		}
	}
	if strings.Contains(s.wrapper, "stale") {
		t.Errorf("want the run's SWARM_RESUME replaced, got %q", s.wrapper)
	}
}

// A report herdr refuses only warns: the agent is still moved and told.
func TestOneReportRefused(t *testing.T) {
	s := newScene(t)
	s.reportErr = errors.New("refused")
	r, why := s.restart()
	eq(t, "restart", Moved, r)
	eq(t, "why", "", why)
	eq(t, "warning", 1, s.count("warn swarm: a: herdr did not take its resume command; its next prompt's hook reports it"))
	eq(t, "moved", 1, s.count("moved a: v1 -> v2"))
}

// The version file is written only once the prompt went, after the moved line.
func TestToldVersionAfterThePrompt(t *testing.T) {
	s := newScene(t)
	s.deliverEr = errors.New("a: herdr did not send it the brief (gone); see herdr agent read a")
	r, why := s.restart()
	eq(t, "restart", Left, r)
	eq(t, "why", "restarted on v2, but was not told the new swarm.sh path", why)
	eq(t, "moved", 0, s.count("moved "))
	if _, err := os.Stat(filepath.Join(s.dir, "versions", "a")); err == nil {
		t.Error("want no version file when the prompt did not go")
	}
	if !strings.HasSuffix(s.stderr.String(), "swarm: a: herdr did not send it the brief (gone); see herdr agent read a\nswarm: a: restarted on v2, but was not told the new swarm.sh path\n") {
		t.Errorf("want Deliver's die, then Told's, got %q", s.stderr.String())
	}

	s = newScene(t)
	r, _ = s.restart()
	eq(t, "restart", Moved, r)
	eq(t, "moved", 1, s.count("moved a: v1 -> v2 (version file there: false)"))
	b, err := os.ReadFile(filepath.Join(s.dir, "versions", "a"))
	eq(t, "version file", "v2\n", string(b))
	eq(t, "read", nil, err)
	tell := "deliver a w:1 swarm.sh upgrade restarted you on swarm-dev v2. Its swarm.sh is /plugin/2/bin/swarm.sh: use that path wherever your brief names another. " +
		"The restart stopped any background command, subagent or monitor you had running (a wait-pr, a codex-review, a watch): start again any you still need. " + toldThen
	eq(t, "tell", 1, s.count(tell))
}

func TestToldThen(t *testing.T) {
	s := newScene(t)
	d := s.deps()
	eq(t, "why", "", d.Told(agentA, "v2", "Your handover is h."))
	if !strings.HasSuffix(s.log[0], "start again any you still need. Your handover is h.") {
		t.Errorf("want the caller's then, got %q", s.log[0])
	}
}

// Env's refusal comes first, before the agent's state is read or a key sent.
func TestRestartEnvRefused(t *testing.T) {
	s := newScene(t)
	s.envErr = errors.New("env: FOO is not set")
	s.states = []string{"busy"}
	r, why := s.restart()
	eq(t, "restart", Left, r)
	eq(t, "why", "env: FOO is not set", why)
	eq(t, "waits", 0, s.count("wait "))
	s.noKey()
	eq(t, "stderr", "swarm: a: env: FOO is not set, left on v1\n", s.stderr.String())
}

// Restart's why for each die text is bash's: upgrade_restart's cut, recorded in testdata.
func TestRestartWhy(t *testing.T) {
	data, err := os.ReadFile("testdata/restart_why.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct{ Die, Hint, Why string }
	if err := json.Unmarshal(data, &cases); err != nil || len(cases) == 0 {
		t.Fatalf("testdata/restart_why.json: %v, %d cases", err, len(cases))
	}
	for _, c := range cases {
		eq(t, c.Die, c.Why, toldWhy("a", c.Die, c.Hint))
	}
}

// Each failure once the hint is written keeps it and prints it after the die line; a resume file that
// cannot be written fails before the hint, so it sends no key.
func TestOneFailuresAfterTheHint(t *testing.T) {
	for _, c := range []struct {
		name, why, hint string
		set             func(s *scene)
	}{
		{"resume file", "a: could not write its resume files in /r", "",
			func(s *scene) { s.fileErr = errors.New("a: could not write its resume files in /r") }},
		{"clean env", "a: the pane's shell did not take the agent's environment: no pane w:1", resumeHint,
			func(s *scene) { s.cleanOut = "no pane w:1" }},
		{"start", "a: herdr could not start it again (pane gone", resumeHint,
			func(s *scene) { s.startOut = "pane gone\nexit 1)" }},
		{"fresh end", "a: its claude exited, but pane w:1 could not be closed for a fresh start: close it, then run swarm.sh restart s", freshHint,
			func(s *scene) {
				s.list, s.story = listOnce, true
				s.endErr = errors.New("a: its claude exited, but pane w:1 could not be closed for a fresh start: close it, then run swarm.sh restart s")
			}},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := newScene(t)
			c.set(s)
			o := s.one()
			eq(t, "why", c.why, o.Why)
			eq(t, "hint", c.hint, o.Hint)
			if c.hint == "" {
				s.noKey()
				eq(t, "hints set", 0, s.count("hint a not"))
				return
			}
			if !strings.HasSuffix(s.stderr.String(), "\nswarm: a: "+c.hint+"\n") {
				t.Errorf("want the hint printed after the die line, got %q", s.stderr.String())
			}
			if slices.Contains(s.log, "hint a ") {
				t.Errorf("want the hint left set, got it cleared: %q", s.log)
			}
		})
	}
}

// Restart cuts Env's refusal at its first line, as die wrote only that to its file.
func TestRestartEnvFirstLine(t *testing.T) {
	s := newScene(t)
	s.envErr = errors.New("env: FOO is not set\nmore")
	r, why := s.restart()
	eq(t, "restart", Left, r)
	eq(t, "why", "env: FOO is not set", why)
	eq(t, "stderr", "swarm: a: env: FOO is not set\nmore, left on v1\n", s.stderr.String())
}
