package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/drive"
	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/next"
)

// driveStub is the bin/swarm.sh the drive's tests run each form through. It logs each call's
// arguments, one line a call, to bin/log beside it. A close then logs each kept report it finds
// under .swarm/drive/reports/ as `kept <file>`, and writes the ok close line a logged close writes
// to events.tsv. A form named on a line of bin/block waits there until bin/release exists. A call
// whose first two arguments are a line of bin/fail exits 1. A grants <slug>, a read, logs nothing: it
// prints bin/grants-<slug>, or none when there is none, and exits 1 while bin/grants-fails is there.
const driveStub = `#!/usr/bin/env bash
dir="$(dirname "$0")"
if [ "$1" = grants ]; then
  if [ -e "$dir/grants-fails" ]; then exit 1; fi
  if [ -f "$dir/grants-$2" ]; then cat "$dir/grants-$2"; else echo none; fi
  exit 0
fi
echo "$*" >> "$dir/log"
if [ -f "$dir/fail" ] && grep -qxF -- "$1 $2" "$dir/fail"; then exit 1; fi
if [ "$1" = close ]; then
  for f in "$SWARM_PROJECT"/.swarm/drive/reports/*.md; do
    if [ -f "$f" ]; then echo "kept $(basename "$f")" >> "$dir/log"; fi
  done
  printf '%s\tclose\t%s\t-\tok\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$2" >> "$SWARM_PROJECT/.swarm/events.tsv"
fi
if [ -f "$dir/block" ] && grep -qxF -- "$1" "$dir/block"; then
  n=0
  while [ ! -f "$dir/release" ] && [ "$n" -lt 1200 ]; do sleep 0.05; n=$((n + 1)); done
fi
exit 0
`

// drivePoll is how often a test reads the stub's log while it waits for a form.
const drivePoll = 20 * time.Millisecond

// driveAgo is how old the fixture's files are: past queue_minutes, so a ready story is startable.
const driveAgo = 2 * time.Hour

// driveIdleList is herdr's agent list with conductor conduct-e idle in pane w1:p1.
const driveIdleList = `{"result":{"agents":[{"name":"conduct-e","pane_id":"w1:p1","agent_status":"idle"}]}}`

// driveRepo is a git where each checkout's origin is github.com/o/<the folder's name>, but bare has
// no origin, and every other call gives nothing.
type driveRepo struct {
	stallsRepo
	bare string
}

func (r driveRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	if call.Args[0] != "remote" {
		return iface.GitResult{}, nil
	}
	if call.Dir == r.bare {
		return iface.GitResult{Code: 2, Stderr: "error: No such remote 'origin'\n"}, nil
	}
	return iface.GitResult{Stdout: "https://github.com/o/" + filepath.Base(call.Dir) + ".git\n"}, nil
}

// driveNoAgents is herdr's agent list with no agent in it.
const driveNoAgents = `{"result":{"agents":[]}}`

// herdrList is the fixture's herdr agent list, driveNoAgents when it sets none.
func (f driveFixture) herdrList() string {
	if f.herdr == "" {
		return driveNoAgents
	}
	return f.herdr
}

// driveHerdr is a herdr whose agent list is list, and whose every pane shows pane, or whose pane read
// is cut short when cut is set.
type driveHerdr struct {
	iface.AgentRunner
	list, pane string
	cut        bool
}

func (h driveHerdr) Agents(time.Duration) ([]byte, error) { return []byte(h.list), nil }

func (h driveHerdr) ReadPane(string, time.Duration) (string, bool, error) {
	if h.cut {
		return "", true, errors.New("herdr agent read was cut short")
	}
	return h.pane, false, nil
}

// driveHost is a gh whose one read is the open PR list the tick reads before it collects a report,
// which gives prs[<owner/repo>] (none for a repo prs does not name). Any other gh call fails the test:
// no fixture story has a findings file.
type driveHost struct {
	t   *testing.T
	prs map[string]string
}

// driveOpenList is the gh pr list call the tick reads a repo's open PRs with, past its -R <repo>.
var driveOpenList = []string{"--state", "open", "--limit", stallsPRLimit, "--json", "url,headRefName,isCrossRepository"}

func (h driveHost) Run(_ context.Context, args ...string) iface.GhResult {
	if len(args) > 3 && args[0] == "pr" && args[1] == "list" && args[2] == "-R" && slices.Equal(args[4:], driveOpenList) {
		if list, ok := h.prs[args[3]]; ok {
			return iface.GhResult{Stdout: []byte(list)}
		}
		return iface.GhResult{Stdout: []byte("[]")}
	}
	h.t.Errorf("gh was run: %q", args)
	return iface.GhResult{Exit: 1}
}

// driveFixture is a project and the plugin root whose bin/swarm.sh is driveStub.
type driveFixture struct {
	t           *testing.T
	home, proj  string
	herdr       string            // herdr's agent list, "" for one that lists no agent (driveNoAgents)
	pane        string            // what every pane herdr reads shows
	paneCut     bool              // every pane read is cut short
	prs         map[string]string // gh's open PR list of each owner/repo, none for a repo it does not name
	bare        string            // a checkout with no origin (driveRepo)
	boardInRepo bool              // the board is in the project's repo, so a finish PR opens there
	settings    []setting         // settings on top of the frame's own
}

// driveRow is an events.tsv line at at.
func driveRow(at time.Time, cols ...string) string {
	return strings.Join(append([]string{at.UTC().Format(driveTimeLayout)}, cols...), "\t") + "\n"
}

// newDriveFixture makes a project holding files (by path under it), each written driveAgo ago, with
// .swarm/events.tsv holding rows and the board's stories and epics folders.
func newDriveFixture(t *testing.T, files map[string]string, rows ...string) driveFixture {
	t.Helper()
	f := driveFixture{t: t, home: t.TempDir(), proj: filepath.Join(t.TempDir(), "proj")}
	files[".swarm/events.tsv"] = strings.Join(rows, "")
	past := time.Now().Add(-driveAgo)
	for name, text := range files {
		path := filepath.Join(f.proj, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, past, past); err != nil {
			t.Fatal(err)
		}
	}
	for _, dir := range []string{filepath.Join(f.home, "bin"), filepath.Join(f.proj, "docs", "stories"), filepath.Join(f.proj, "docs", "epics")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeExecutable(t, filepath.Join(f.home, "bin", "swarm.sh"), driveStub)
	return f
}

// frame is the fixture's frame, as bin/swarm.sh hands it over.
func (f driveFixture) frame() frame {
	return frame{home: f.home, project: f.proj, board: filepath.Join(f.proj, "docs"), boardInRepo: f.boardInRepo,
		settings: append([]setting{{key: "queue_minutes", value: "30"}, {key: "tidy_minutes", value: "60"},
			{key: reposDirKey, value: filepath.Join(f.home, "repos")}}, f.settings...)}
}

// driveGrantsEpics is what swarm.sh grants prints for an epic under an agreed HLD that grants epics.
const driveGrantsEpics = "docs/hld/h.md\nepics\n"

// grant makes the stub's swarm.sh grants <slug> print text.
func (f driveFixture) grant(slug, text string) {
	f.t.Helper()
	if err := os.WriteFile(filepath.Join(f.home, "bin", "grants-"+slug), []byte(text), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

// driveRun is what one tick left.
type driveRun struct {
	code           int
	stdout, stderr string
}

// tick runs `_drive tick` with args in this process, and fails the test when it leaves the pid file
// holding this process's pid.
func (f driveFixture) tick(args ...string) driveRun {
	f.t.Helper()
	var out, errs bytes.Buffer
	c := &call{args: append([]string{driveTickArg}, args...), stdout: &out, stderr: &errs, frame: f.frame(), store: store.Files{}}
	code := driveCmd(c, driveHost{t: f.t, prs: f.prs}, driveRepo{bare: f.bare}, driveHerdr{list: f.herdrList(), pane: f.pane, cut: f.paneCut})
	if b, err := os.ReadFile(f.pidFile()); err == nil && strings.TrimSpace(string(b)) == strconv.Itoa(os.Getpid()) {
		f.t.Errorf("the tick left its pid in %s", f.pidFile())
	}
	return driveRun{code: code, stdout: out.String(), stderr: errs.String()}
}

// pidFile is the drive's lock.
func (f driveFixture) pidFile() string { return filepath.Join(f.proj, ".swarm", "drive", "pid") }

// log is the lines the stub logged.
func (f driveFixture) log() []string {
	b, err := os.ReadFile(filepath.Join(f.home, "bin", "log"))
	if err != nil {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
}

// unlocked fails the test when the pid file is there.
func (f driveFixture) unlocked() {
	f.t.Helper()
	if _, err := os.Stat(f.pidFile()); err == nil {
		f.t.Errorf("the pid file %s is still there", f.pidFile())
	}
}

// drivePinAfter pins the clock d after now, so the next tick is due on the timer.
func drivePinAfter(t *testing.T, d time.Duration) {
	t.Setenv("SWARM_DASH_NOW", strconv.FormatInt(time.Now().Add(d).Unix(), 10))
}

// driveBoard is a board with conductor conduct-r's report nobody collected, epic f active with its
// stories all gone, and epic e active with story s ready, whose conductor conduct-e runs in pane w1:p1,
// in the tab named for e.
func driveBoard() map[string]string {
	return map[string]string{
		".swarm/conduct-r.report.md": "r merged everything\n",
		"docs/epics/f.md":            "---\nstatus: active\n---\n\n# f\n",
		"docs/epics/e.md":            "---\nstatus: active\n---\n\n# e\n",
		"docs/stories/s.md":          "---\nstatus: ready\nepic: e\nkind: code\n---\n\n# s\n",
		".swarm/state/e":             "w1:p1 conductor\n",
	}
}

// driveBoardRows are the conduct lines that started f's and e's conductors.
func driveBoardRows() []string {
	at := time.Now().Add(-driveAgo)
	return []string{driveRow(at, "conduct", "f", "-", "ok"), driveRow(at, "conduct", "e", "-", "ok")}
}

// If a tick stops running reconcile or unblock, runs them after the plan, runs a form twice, closes a
// conductor before its report is kept, keeps it somewhere other than its need line says, or drops the
// finish, the wake or the due tidy, the first tick goes red. If the next tick repeats the collect or
// wakes the conductor the last tick woke, so a woken conductor that stays idle is never named, the
// second goes red.
func TestDriveTickRunsEachFormOnce(t *testing.T) {
	f := newDriveFixture(t, driveBoard(), driveBoardRows()...)
	f.herdr = driveIdleList
	f.grant("f", driveGrantsEpics)
	info, err := os.Stat(filepath.Join(f.proj, ".swarm", "conduct-r.report.md"))
	if err != nil {
		t.Fatal(err)
	}
	keptName := "r-" + info.ModTime().UTC().Format(driveKeptLayout) + ".md"
	kept := filepath.Join(f.proj, ".swarm", "drive", "reports", keptName)
	note := filepath.Join(f.proj, ".swarm", "drive", "wake.md")
	r := f.tick()
	wantLog := []string{"reconcile", "unblock", "close conduct-r", "kept " + keptName, "finish f",
		"tell conduct-e note " + note, "tidy --yes"}
	if got := f.log(); !slices.Equal(got, wantLog) {
		t.Errorf("a due tick ran:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(wantLog, "\n"))
	}
	want := "need: report: conduct-r reported, kept in " + kept + "\n" +
		"drive: close conduct-r\ndrive: finish f\ndrive: tell conduct-e note " + note + "\ndrive: tidy --yes\n"
	if r.code != driveNeedExit || r.stdout != want {
		t.Errorf("a due tick: exit %d, stdout:\n%s\nstderr %q; want exit %d, stdout:\n%s", r.code, r.stdout, r.stderr, driveNeedExit, want)
	}
	if b, err := os.ReadFile(kept); err != nil || string(b) != "r merged everything\n" {
		t.Errorf("the kept report holds %q (%v); want the report's text", b, err)
	}
	drivePinAfter(t, drive10Minutes+time.Minute)
	r = f.tick()
	wantLog = append(wantLog, "reconcile", "unblock", "finish f")
	if got := f.log(); !slices.Equal(got, wantLog) {
		t.Errorf("the next tick ran:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(wantLog, "\n"))
	}
	want = "need: idle: conductor conduct-e is still idle after the last tick's wake\ndrive: finish f\n"
	if r.code != driveNeedExit || r.stdout != want {
		t.Errorf("the next tick: exit %d, stdout:\n%s\nstderr %q; want exit %d, stdout:\n%s", r.code, r.stdout, r.stderr, driveNeedExit, want)
	}
	f.unlocked()
}

// drive10Minutes is drive.TickMinutes as a duration, written out so a change there goes red here.
const drive10Minutes = 10 * time.Minute

// driveEpicsBoard is a board with active epics a, b and c, each with a ready story, where c's conductor
// runs (its tab record, in the tab named for c). Its tidy ran now, so no tidy is due.
func driveEpicsBoard(t *testing.T) driveFixture {
	t.Helper()
	files := map[string]string{".swarm/state/c": "w1:p9 conductor\n"}
	for _, e := range []string{"a", "b", "c"} {
		files["docs/epics/"+e+".md"] = "---\nstatus: active\n---\n\n# " + e + "\n"
		files["docs/stories/"+e+"1.md"] = "---\nstatus: ready\nepic: " + e + "\nkind: code\n---\n\n# " + e + "1\n"
	}
	return newDriveFixture(t, files, driveRow(time.Now(), "tidy", "-", "-", "ok"))
}

// driveConducts is the conduct forms the stub logged.
func (f driveFixture) driveConducts() []string {
	var out []string
	for _, l := range f.log() {
		if strings.HasPrefix(l, "conduct ") {
			out = append(out, l)
		}
	}
	return out
}

// If the drive started no conductor for an epic next names, started two in one tick, started one for
// an epic whose conductor runs, started the same epic again once its conductor's tab record is there,
// or did not log the start, a row here goes red.
func TestDriveStartsOneConductorATick(t *testing.T) {
	f := driveEpicsBoard(t)
	r := f.tick()
	if got := f.driveConducts(); !slices.Equal(got, []string{"conduct a"}) || r.stdout != "drive: conduct a\n" {
		t.Errorf("the first tick started %q and printed %q (stderr %q); want conduct a alone", got, r.stdout, r.stderr)
	}
	events, err := os.ReadFile(filepath.Join(f.proj, ".swarm", "events.tsv"))
	if err != nil || !regexp.MustCompile(`(?m)\tdrive\tconduct\t[^\t]+\tok ~~ on=a$`).Match(events) {
		t.Errorf("events.tsv holds %q (%v); want a drive conduct ok line on a", events, err)
	}
	// start_conductor writes a's tab record; the stub does not.
	if err := os.WriteFile(filepath.Join(f.proj, ".swarm", "state", "a"), []byte("w1:p5 conductor\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	drivePinAfter(t, drive10Minutes+time.Minute)
	r = f.tick()
	if got := f.driveConducts(); !slices.Equal(got, []string{"conduct a", "conduct b"}) || r.stdout != "drive: conduct b\n" {
		t.Errorf("the next tick left %q started and printed %q (stderr %q); want conduct b after conduct a", got, r.stdout, r.stderr)
	}
	f.unlocked()
}

// If --load-held stopped holding a conductor start, or held it with no need line for each epic, an
// overloaded machine would take a new conductor or the lead would not know why none started: this goes red.
func TestDriveLoadHeldStartsNoConductor(t *testing.T) {
	f := driveEpicsBoard(t)
	r := f.tick(driveLoadHeld)
	want := "need: load: over max_load, so no conductor is started for epic a\n" +
		"need: load: over max_load, so no conductor is started for epic b\n"
	if got := f.driveConducts(); len(got) != 0 || r.code != driveNeedExit || r.stdout != want {
		t.Errorf("with --load-held: started %q, exit %d, stdout %q, stderr %q; want none, exit %d, %q", got, r.code, r.stdout, r.stderr, driveNeedExit, want)
	}
	f.unlocked()
}

// If an epic whose start failed last tick came first again, the epics after it would never start; if
// a conductor started for an epic whose collected report is newer than every board change, it would
// stop as the last did, tick after tick; if one started while a running conductor's pane shows it
// stopped on an API error or an expired login, or one whose pane read was cut short, it would stop the
// same way; if a stopped conductor that has reported (the backlog's, or one whose name is cut) held
// every start, the board would wait on a conductor that is done. Each goes red.
func TestDriveConductorStartPassesOver(t *testing.T) {
	f := driveEpicsBoard(t)
	if err := os.WriteFile(filepath.Join(f.home, "bin", "fail"), []byte("conduct a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f.tick()
	drivePinAfter(t, drive10Minutes+time.Minute)
	f.tick()
	if got := f.driveConducts(); !slices.Equal(got, []string{"conduct a", "conduct b"}) {
		t.Errorf("after a's start failed the ticks started %q; want conduct a, then conduct b", got)
	}

	g := driveEpicsBoard(t)
	report := filepath.Join(g.proj, ".swarm", "conduct-a.report.md")
	at := time.Now().Add(-time.Hour)
	if err := os.WriteFile(report, []byte("a stopped\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(report, at, at); err != nil {
		t.Fatal(err)
	}
	// The folders as old as their files: a story added or removed since the report would make it newer.
	past := time.Now().Add(-driveAgo)
	for _, dir := range []string{"stories", "epics"} {
		if err := os.Chtimes(filepath.Join(g.proj, "docs", dir), past, past); err != nil {
			t.Fatal(err)
		}
	}
	collected := driveRow(time.Now().Add(-30*time.Minute), "close", "conduct-a", "-", "ok")
	if err := os.WriteFile(filepath.Join(g.proj, ".swarm", "events.tsv"), []byte(collected+driveRow(time.Now(), "tidy", "-", "-", "ok")), 0o644); err != nil {
		t.Fatal(err)
	}
	r := g.tick()
	want := "need: conduct: no conductor started for epic a: no story or epic changed after " + report +
		", so a new one would stop as the last did; read it\ndrive: conduct b\n"
	if got := g.driveConducts(); !slices.Equal(got, []string{"conduct b"}) || r.stdout != want {
		t.Errorf("with a's collected report newest: started %q, stdout %q, stderr %q; want conduct b, %q", got, r.stdout, r.stderr, want)
	}
	f.unlocked()
	g.unlocked()
	apiError := "❯ Read the brief and follow it.\n⏺ API Error: 500 Internal server error\n"
	for kind, pane := range map[string]string{
		"stopped on an API error, which would stop a new one too":                                           apiError,
		"stopped on an expired login, which would stop a new one too":                                       "❯ Read the brief and follow it.\n⏺ Login expired · Please run /login\n",
		"'s pane could not be read, so whether it stopped on an expired login or an API error is not known": "",
	} {
		h := driveEpicsBoard(t)
		h.herdr = `{"result":{"agents":[{"name":"conduct-c","pane_id":"w1:p9","agent_status":"idle"}]}}`
		h.pane, h.paneCut = pane, pane == ""
		r := h.tick()
		sep := " "
		if strings.HasPrefix(kind, "'") {
			sep = ""
		}
		want := "need: conduct: no conductor started: conduct-c" + sep + kind + "\n"
		if got := h.driveConducts(); len(got) != 0 || r.stdout != want {
			t.Errorf("with conduct-c's pane %q: started %q, stdout %q, stderr %q; want none, %q", pane, got, r.stdout, r.stderr, want)
		}
		h.unlocked()
	}
	// The backlog's conductor, and one whose epic's name is cut, write their reports under their group.
	long := "a-very-long-epic-name-that-is-cut-short"
	for _, group := range []string{"backlog", long} {
		h := driveEpicsBoard(t)
		name := drive.BacklogConductor(h.proj)
		if group != "backlog" {
			name = next.FrontConductor(group)
		}
		report := filepath.Join(h.proj, ".swarm", "conduct-"+group+".report.md")
		if err := os.WriteFile(report, []byte("done\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		h.herdr = `{"result":{"agents":[{"name":"` + name + `","pane_id":"w1:p9","agent_status":"idle"}]}}`
		h.pane = apiError
		h.tick()
		if got := h.driveConducts(); !slices.Equal(got, []string{"conduct a"}) {
			t.Errorf("with %s reported and stopped on an API error: started %q; want conduct a", name, got)
		}
		h.unlocked()
	}
}

// If the tick stops reading when a tidy last ran, or a not-due tick runs anything (reconcile and
// unblock too), this goes red.
func TestDriveTimers(t *testing.T) {
	now := time.Now()
	f := newDriveFixture(t, map[string]string{}, driveRow(now, "tidy", "-", "-", "ok"))
	if r := f.tick(); r.code != 0 || r.stdout != "" || !slices.Equal(f.log(), []string{"reconcile", "unblock"}) {
		t.Errorf("a tick 0 min after a tidy: exit %d, stdout %q, ran %q; want reconcile and unblock alone", r.code, r.stdout, f.log())
	}
	for i := range 3 {
		if r := f.tick(); r.code != 0 || r.stdout != "" || len(f.log()) != 2 {
			t.Errorf("not-due tick %d: exit %d, stdout %q, ran %q; want nothing run past the first tick's two", i+1, r.code, r.stdout, f.log())
		}
	}
	f.unlocked()
}

// If the drive's tidy_minutes default (bin/settings/325-tidy_minutes) goes back to 60, or the drive
// stops falling back to it when the frame holds no tidy_minutes, the tidy 31 min ago is not due and
// this goes red; if the tick runs a tidy before the default has passed, the one 29 min ago goes red.
func TestDriveTidyDefaultDue(t *testing.T) {
	for _, tc := range []struct {
		ago  time.Duration
		want []string
	}{
		{31 * time.Minute, []string{"reconcile", "unblock", "tidy --yes"}},
		{29 * time.Minute, []string{"reconcile", "unblock"}},
	} {
		f := newDriveFixture(t, map[string]string{}, driveRow(time.Now().Add(-tc.ago), "tidy", "-", "-", "ok"))
		fr := f.frame()
		fr.settings = slices.DeleteFunc(fr.settings, func(s setting) bool { return s.key == driveTidyKey })
		var out, errs bytes.Buffer
		c := &call{args: []string{driveTickArg}, stdout: &out, stderr: &errs, frame: fr, store: store.Files{}}
		code := driveCmd(c, driveHost{t: t}, driveRepo{}, driveHerdr{list: f.herdrList()})
		if code != 0 || !slices.Equal(f.log(), tc.want) {
			t.Errorf("a tick %s after a tidy, no tidy_minutes in the frame: exit %d, ran %q, stderr %q; want %q",
				tc.ago, code, f.log(), errs.String(), tc.want)
		}
		f.unlocked()
	}
}

// If --load-held stops holding the wake, holds anything else, or holds it with no need line saying so,
// this goes red.
func TestDriveLoadHeldDropsTheWake(t *testing.T) {
	board := driveBoard()
	delete(board, ".swarm/conduct-r.report.md")
	f := newDriveFixture(t, board, append(driveBoardRows(), driveRow(time.Now(), "tidy", "-", "-", "ok"))...)
	f.herdr = driveIdleList
	f.grant("f", driveGrantsEpics)
	r := f.tick(driveLoadHeld)
	if got := f.log(); !slices.Equal(got, []string{"reconcile", "unblock", "finish f"}) {
		t.Errorf("with --load-held the tick ran %q; want reconcile, unblock and the finish alone", got)
	}
	want := "need: load: over max_load, so conductor conduct-e is not woken\ndrive: finish f\n"
	if r.code != driveNeedExit || r.stdout != want {
		t.Errorf("with --load-held: exit %d, stdout %q, stderr %q; want exit %d, %q", r.code, r.stdout, r.stderr, driveNeedExit, want)
	}
	f.unlocked()
}

// An epic with no story left is finished by the tick only where next names it in a finish line and a
// grant lets the drive: the HLD over it grants epics, or lead_epics = on. If the tick finishes one with
// no grant, or with a grant other than epics, or takes a failed grants read as a grant, it takes the
// lead's check of the Done when; if it drops the finish under a grant, the epic holds every epic after
// it; if it says nothing where it does not finish, nobody is told. If it finishes one with a story
// left, or one whose conductor is at work (stalls still lists that one as having no stories left),
// it finishes what next does not name. A split epic with no child epic left is finished under the same
// grants, and the line that asks for the lead says so. Each case goes red.
func TestDriveFinishNeedsAGrant(t *testing.T) {
	asked := "need: finish: epic f has no story left on the board, and no HLD over it grants epics with lead_epics off: " +
		"check its Done when, then run swarm.sh finish f\n"
	const epicFile = "docs/epics/f.md"
	split := "---\nstatus: split\n---\n\n# f\n"
	askedSplit := strings.Replace(asked, "no story left", "no child epic left", 1)
	for _, c := range []struct {
		name, grants string
		failing      bool
		settings     []setting
		files        map[string]string
		finish       bool
		stdout       string
	}{
		{name: "no grant", stdout: asked},
		{name: "an HLD that grants epics", grants: driveGrantsEpics, finish: true, stdout: "drive: finish f\n"},
		{name: "an HLD that grants stories alone", grants: "docs/hld/h.md\nstories\nmerge\n", stdout: asked},
		{name: "lead_epics = on", settings: []setting{{key: driveLeadEpicsKey, value: driveSettingOn}}, finish: true, stdout: "drive: finish f\n"},
		{name: "a grants read that fails", grants: driveGrantsEpics, failing: true,
			stdout: "need: finish: epic f has no story left on the board, and swarm.sh grants f failed (exit 1), so it is not finished: " +
				"check its Done when, then run swarm.sh finish f\n"},
		{name: "a story left", grants: driveGrantsEpics,
			files: map[string]string{"docs/stories/s.md": "---\nstatus: blocked\nepic: f\nkind: code\n---\n\n# s\n"}},
		{name: "a split epic, no grant", files: map[string]string{epicFile: split}, stdout: askedSplit},
		{name: "a split epic, an HLD that grants epics", grants: driveGrantsEpics, files: map[string]string{epicFile: split},
			finish: true, stdout: "drive: finish f\n"},
		{name: "a split epic, lead_epics = on", settings: []setting{{key: driveLeadEpicsKey, value: driveSettingOn}},
			files: map[string]string{epicFile: split}, finish: true, stdout: "drive: finish f\n"},
		{name: "a split epic, a child left", settings: []setting{{key: driveLeadEpicsKey, value: driveSettingOn}},
			files: map[string]string{epicFile: split, "docs/epics/c.md": "---\nstatus: later\nparent: f\n---\n\n# c\n"}},
		{name: "its conductor at work", grants: driveGrantsEpics, files: map[string]string{".swarm/state/f": "w1:p1 conductor\n"}},
	} {
		files := map[string]string{epicFile: "---\nstatus: active\n---\n\n# f\n"}
		for k, v := range c.files {
			files[k] = v
		}
		now := time.Now()
		f := newDriveFixture(t, files, driveRow(now.Add(-driveAgo), "conduct", "f", "-", "ok"), driveRow(now, "tidy", "-", "-", "ok"))
		f.settings = c.settings
		if c.grants != "" {
			f.grant("f", c.grants)
		}
		if c.failing {
			f.grant("fails", "")
		}
		r := f.tick()
		want, code := []string{"reconcile", "unblock"}, 0
		if c.finish {
			want = append(want, "finish f")
		}
		if strings.HasPrefix(c.stdout, "need: ") {
			code = driveNeedExit
		}
		if got := f.log(); !slices.Equal(got, want) || r.stdout != c.stdout || r.code != code {
			t.Errorf("%s: exit %d, ran %q, stdout %q, stderr %q; want exit %d, ran %q, stdout %q", c.name, r.code, got, r.stdout, r.stderr, code, want, c.stdout)
		}
		f.unlocked()
	}
}

// If a need line is printed again on the next tick while it stands, or the exit says a need when none
// was printed, a lead's wait would wake on the same line every tick: this goes red.
func TestDriveNeedPrintedOnce(t *testing.T) {
	f := newDriveFixture(t, map[string]string{"docs/stories/l.md": "---\nstatus: ready\nepic: x\nkind: lead\n---\n\n# l\n"},
		driveRow(time.Now(), "tidy", "-", "-", "ok"))
	r := f.tick()
	want := "need: lead: l is a ready kind: lead story, an owner's decision\n"
	if r.code != driveNeedExit || r.stdout != want {
		t.Errorf("the first tick: exit %d, stdout %q, stderr %q; want exit %d, %q", r.code, r.stdout, r.stderr, driveNeedExit, want)
	}
	drivePinAfter(t, drive10Minutes+time.Minute)
	if r = f.tick(); r.code != 0 || r.stdout != "" || len(f.log()) != 4 {
		t.Errorf("the next tick: exit %d, stdout %q, ran %q; want exit 0, nothing printed, reconcile and unblock run again", r.code, r.stdout, f.log())
	}
	f.unlocked()
}

// A tick killed while its tell lands leaves a started line and no ok one. If the next tick reads that
// as no wake, the conductor gets the note twice; if it reads a failed tell as a wake, a conductor no
// note reached is never woken. Each goes red.
func TestDriveWakeAfterAKill(t *testing.T) {
	board := driveBoard()
	delete(board, ".swarm/conduct-r.report.md")
	note := "tell conduct-e note "
	for outcome, woken := range map[string]bool{"started": true, "failed": false} {
		now := time.Now()
		rows := append(driveBoardRows(), driveRow(now, "tidy", "-", "-", "ok"),
			driveRow(now, "drive", "tell", "-", outcome+" ~~ on=conduct-e stories=s"))
		f := newDriveFixture(t, board, rows...)
		f.herdr = driveIdleList
		f.tick()
		if told := slices.ContainsFunc(f.log(), func(l string) bool { return strings.HasPrefix(l, note) }); told == woken {
			t.Errorf("after a %s tell the tick ran %q; want the note sent again: %v", outcome, f.log(), !woken)
		}
		f.unlocked()
	}
}

// If a tick woke a conductor again for the stories its last ok wake was for, on the second tick after
// it or any later one, each wake would re-read its session for nothing. If a changed list waited, or a
// failed wake counted as one, new work would wait; if a failed wake dropped the ok one before it, the
// conductor would be woken twice for the same stories. Each goes red.
func TestDriveWakesOnChangedStories(t *testing.T) {
	board := driveBoard()
	delete(board, ".swarm/conduct-r.report.md")
	f := newDriveFixture(t, board, driveBoardRows()...)
	f.herdr = driveIdleList
	story := func(slug string) string { return filepath.Join(f.proj, "docs", "stories", slug+".md") }
	fail := filepath.Join(f.home, "bin", "fail")
	add := func(slug string) {
		if err := os.WriteFile(story(slug), []byte("---\nstatus: ready\nepic: e\nkind: code\n---\n\n# "+slug+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		past := time.Now().Add(-driveAgo)
		if err := os.Chtimes(story(slug), past, past); err != nil {
			t.Fatal(err)
		}
	}
	remove := func(path string) {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	failTell := func() {
		if err := os.WriteFile(fail, []byte("tell conduct-e\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for i, c := range []struct {
		name   string
		before func()
		tells  int
		need   bool
	}{
		{"the first idle line", func() {}, 1, false},
		{"the same line on the second tick", func() {}, 0, true},
		{"the same line on the third tick", func() {}, 0, false}, // its need line is printed once
		{"a story more, its tell failing", func() { add("t"); failTell() }, 1, false},
		{"the list before the failed wake", func() { remove(story("t")) }, 0, true},
		{"the story back, its tell still failing", func() { add("t") }, 1, false},
		{"the same line after a failed wake", func() { remove(fail) }, 1, false},
		{"the same line after its ok wake", func() {}, 0, true},
		{"a story fewer", func() { remove(story("s")) }, 1, false},
	} {
		c.before()
		drivePinAfter(t, time.Duration(i)*(drive10Minutes+time.Minute))
		ran := len(f.log())
		r := f.tick()
		tells := 0
		for _, l := range f.log()[ran:] {
			if strings.HasPrefix(l, "tell conduct-e note ") {
				tells++
			}
		}
		need := strings.Contains(r.stdout, "need: idle: conductor conduct-e is still idle after the last tick's wake\n")
		if tells != c.tells || need != c.need {
			t.Errorf("%s: %d tells, still-idle need %v; want %d, %v (stdout %q, stderr %q)", c.name, tells, need, c.tells, c.need, r.stdout, r.stderr)
		}
	}
	f.unlocked()
}

// If the tick stops taking over a dead holder's pid file, or an empty one its taker left long ago, the
// drive stops for good; if it takes over a young empty one, a tick still writing its pid has two
// holders. If it takes over while another tick holds the reclaim lock, two ticks that both found the
// holder dead can both tick. If it breaks a reclaim lock a killed tick left, it can break a live
// tick's new one; if it stops there without a need line, the drive stops with nobody told; if that line
// echoes a lock that holds no pid, a lock linked to a credential file prints it. Each goes red.
func TestDriveDeadHolder(t *testing.T) {
	dead := exec.Command("true")
	if err := dead.Run(); err != nil {
		t.Fatal(err)
	}
	deadPid := strconv.Itoa(dead.ProcessState.Pid())
	for name, tc := range map[string]struct {
		content, reclaim string // the pid file's, and the reclaim lock's ("" for none)
		age              time.Duration
		runs             bool
		code             int
		stdout           string // with the reclaim lock's path for %s
	}{
		"dead pid":               {deadPid + "\n", "", 0, true, 0, ""},
		"old empty file":         {"", "", drive10Minutes + time.Minute, true, 0, ""},
		"young empty one":        {"", "", 0, false, 0, ""},
		"dead pid, reclaim held": {deadPid + "\n", strconv.Itoa(os.Getpid()) + "\n", 0, false, 0, ""},
		"dead pid, reclaim left": {deadPid + "\n", deadPid + "\n", 0, false, driveNeedExit,
			"need: lock: %s was left by a drive tick that died (pid " + deadPid + "), so the drive is stopped: " +
				"remove it once no swarm.sh _drive tick runs\n"},
		"dead pid, reclaim holds no pid": {deadPid + "\n", "a-secret-token\n", 0, false, driveNeedExit,
			"need: lock: %s was left by a drive tick that died (content that is no pid), so the drive is stopped: " +
				"remove it once no swarm.sh _drive tick runs\n"},
	} {
		f := newDriveFixture(t, map[string]string{}, driveRow(time.Now(), "tidy", "-", "-", "ok"))
		files := map[string]string{f.pidFile(): tc.content}
		if tc.reclaim != "" {
			files[f.pidFile()+".reclaim"] = tc.reclaim
		}
		at := time.Now().Add(-tc.age)
		for path, text := range files {
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.Chtimes(path, at, at); err != nil {
				t.Fatal(err)
			}
		}
		r := f.tick()
		want := tc.stdout
		if want != "" {
			want = fmt.Sprintf(want, f.pidFile()+".reclaim")
		}
		if ran := len(f.log()) > 0; ran != tc.runs || r.code != tc.code || r.stdout != want {
			t.Errorf("%s: exit %d, stdout %q, ran %q, stderr %q; want it run: %v, exit %d, stdout %q",
				name, r.code, r.stdout, f.log(), r.stderr, tc.runs, tc.code, want)
		}
		for path := range files {
			if _, err := os.Stat(path); tc.runs == (err == nil) {
				t.Errorf("%s: %s is there: %v; want it there only when the tick left it", name, path, err == nil)
			}
		}
	}
}

// If a wake runs when its started line cannot be logged, a tick killed while the note lands leaves
// nothing to stop the next tick sending it again: this goes red.
func TestDriveWakeNeedsItsStartedLine(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes a file its mode denies")
	}
	board := driveBoard()
	delete(board, ".swarm/conduct-r.report.md")
	f := newDriveFixture(t, board, append(driveBoardRows(), driveRow(time.Now(), "tidy", "-", "-", "ok"))...)
	f.herdr = driveIdleList
	if err := os.Chmod(filepath.Join(f.proj, ".swarm", "events.tsv"), 0o444); err != nil {
		t.Fatal(err)
	}
	r := f.tick()
	if slices.ContainsFunc(f.log(), func(l string) bool { return strings.HasPrefix(l, "tell ") }) {
		t.Errorf("with events.tsv read-only the tick ran %q; want no tell", f.log())
	}
	want := "drive: tell conduct-e note " + filepath.Join(f.proj, ".swarm", "drive", "wake.md") + " failed (its started line could not be logged: "
	if !strings.Contains(r.stdout, want) {
		t.Errorf("with events.tsv read-only the tick printed %q; want a line starting %q", r.stdout, want)
	}
	f.unlocked()
}

// A stories folder that cannot be listed reads as no stories, so every active epic would look empty.
// If the tick plans from it, it finishes epics whose stories are still open: this goes red.
func TestDriveUnlistableBoard(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root lists a folder its mode denies")
	}
	f := newDriveFixture(t, driveBoard(), driveBoardRows()...)
	f.herdr = driveIdleList
	stories := filepath.Join(f.proj, "docs", "stories")
	if err := os.Chmod(stories, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(stories, 0o755) })
	r := f.tick()
	if got := f.log(); !slices.Equal(got, []string{"reconcile", "unblock"}) || r.code != 1 || r.stdout != "" ||
		!strings.Contains(r.stderr, "the board's stories folder cannot be listed") {
		t.Errorf("an unlistable stories folder: exit %d, ran %q, stdout %q, stderr %q; want exit 1 and nothing planned", r.code, got, r.stdout, r.stderr)
	}
	f.unlocked()
}

// If a report that could not be kept is still collected, or its need line says it was kept, a
// conductor's report is lost with nobody told: this goes red.
func TestDriveUnkeptReport(t *testing.T) {
	f := newDriveFixture(t, map[string]string{".swarm/conduct-r.report.md": "r\n", ".swarm/drive/reports": "a file, not a folder\n"},
		driveRow(time.Now(), "tidy", "-", "-", "ok"))
	r := f.tick()
	if got := f.log(); !slices.Equal(got, []string{"reconcile", "unblock"}) {
		t.Errorf("a report that could not be kept: the tick ran %q; want no close", got)
	}
	want := "need: report: conduct-r reported in " + filepath.Join(f.proj, ".swarm", "conduct-r.report.md") +
		", but it could not be kept, so it was not collected: "
	if r.code != driveNeedExit || !strings.HasPrefix(r.stdout, want) || strings.Count(r.stdout, "\n") != 1 {
		t.Errorf("a report that could not be kept: exit %d, stdout %q; want exit %d and one line starting %q", r.code, r.stdout, driveNeedExit, want)
	}
	f.unlocked()
}

// If two reports whose long epics share the conductor name agent_name cuts are kept from one file,
// one conductor's report is lost; if their conductors are closed by that cut, which close_epic refuses
// for a cut two recorded conductors share, neither is closed. Each goes red.
func TestDriveReportsKeptByFile(t *testing.T) {
	epics := []string{"long-epic-slug-shared-prefix-one", "long-epic-slug-shared-prefix-two"}
	files := map[string]string{}
	for _, e := range epics {
		files[".swarm/conduct-"+e+".report.md"] = e + "'s report\n"
	}
	f := newDriveFixture(t, files, driveRow(time.Now(), "tidy", "-", "-", "ok"))
	f.tick()
	for _, e := range epics {
		if !slices.Contains(f.log(), "close conduct-"+e) {
			t.Errorf("%s's conductor was not closed by its full name: the tick ran %q", e, f.log())
		}
		kept, err := filepath.Glob(filepath.Join(f.proj, ".swarm", "drive", "reports", e+"-*.md"))
		if err != nil || len(kept) != 1 {
			t.Fatalf("%s: kept %q (%v); want one copy", e, kept, err)
		}
		if b, err := os.ReadFile(kept[0]); err != nil || string(b) != e+"'s report\n" {
			t.Errorf("%s's kept report holds %q (%v); want its own", e, b, err)
		}
	}
	f.unlocked()
}

// If the kept report stops naming a PR review-agent recorded as one no review agent reviews (a story's
// second PR, in another repo), drops an earlier conductor run's record (only the lead's delete clears
// one, so a restart or the story leaving the board must not), names a record of another epic or one
// made after the report, the lead reads a report that hides an unreviewed PR, or blames this
// conductor for another's: this goes red.
func TestDriveKeptReportNamesUnreviewedPRs(t *testing.T) {
	now := time.Now()
	rec := func(ago time.Duration, epic, url string) string {
		return now.Add(-ago).UTC().Format(driveTimeLayout) + "\t" + epic + "\t" + url + "\tit is in o/tmpl, and its story's worktree is in o/app\n"
	}
	at := func(ago time.Duration) string { return now.Add(-ago).UTC().Format(driveTimeLayout) }
	files := map[string]string{
		".swarm/conduct-r.report.md": "r merged one PR; s2's other PR waits on the user\n",
		".swarm/unreviewed/s2":       rec(150*time.Minute, "r", "https://github.com/o/tmpl/pull/7") + rec(time.Hour, "r", "https://github.com/o/tmpl/pull/8"),
		".swarm/unreviewed/s3":       rec(150*time.Minute, "e", "https://github.com/o/tmpl/pull/9"),
		".swarm/unreviewed/s4":       rec(5*time.Hour, "r", "https://github.com/o/tmpl/pull/4"),
	}
	f := newDriveFixture(t, files, driveRow(now.Add(-3*time.Hour), "conduct", "r", "-", "ok"), driveRow(now, "tidy", "-", "-", "ok"))
	f.tick()
	kept, err := filepath.Glob(filepath.Join(f.proj, ".swarm", "drive", "reports", "r-*.md"))
	if err != nil || len(kept) != 1 {
		t.Fatalf("kept %q (%v); want one copy", kept, err)
	}
	why := "it is in o/tmpl, and its story's worktree is in o/app; refused at "
	want := "r merged one PR; s2's other PR waits on the user\n\n## PRs no review agent reviewed\n\n" +
		"swarm.sh added this section. review-agent refused each PR below, because it is not in its story's worktree's repo, " +
		"so it went on with no review agent's review. Review it by hand before it merges. " +
		"Once it is reviewed or merged, delete its lines from .swarm/unreviewed/<slug> (the whole file once none of its PRs is left), so later reports stop naming it.\n\n" +
		"- s2: https://github.com/o/tmpl/pull/7 (" + why + at(150*time.Minute) + ")\n" +
		"- s4: https://github.com/o/tmpl/pull/4 (" + why + at(5*time.Hour) + ")\n"
	if b, err := os.ReadFile(kept[0]); err != nil || string(b) != want {
		t.Errorf("the kept report holds:\n%s\n(%v); want:\n%s", b, err, want)
	}
	f.unlocked()
}

// swarm.sh close logs a long epic's conductor under its full conduct-<epic>, not herdr's cut name. If
// the tick stops reading that line as the collect, it closes the conductor again on every tick: this
// goes red.
func TestDriveReportCollectedUnderFullName(t *testing.T) {
	const epic = "long-epic-slug-shared-prefix-one"
	now := time.Now() // one time for both lines: a close after the tidy would make a tidy due
	f := newDriveFixture(t, map[string]string{".swarm/conduct-" + epic + ".report.md": "done\n"},
		driveRow(now, "tidy", "-", "-", "ok"), driveRow(now, "close", "conduct-"+epic, "-", "ok"))
	if r := f.tick(); r.code != 0 || r.stdout != "" || !slices.Equal(f.log(), []string{"reconcile", "unblock"}) {
		t.Errorf("a report collected under its full name: exit %d, stdout %q, ran %q; want no close", r.code, r.stdout, f.log())
	}
	f.unlocked()
}

// driveHeldBoard is a board in the project's repo (o/proj) where conductor conduct-r has reported,
// with story r1 of epic r still on it, in repo o/app, and story x1 of another epic, in o/proj. Its
// tidy ran now, so no tidy is due.
func driveHeldBoard(t *testing.T) driveFixture {
	t.Helper()
	files := map[string]string{
		".swarm/conduct-r.report.md": "r is done\n",
		"docs/epics/r.md":            "---\nstatus: active\n---\n\n# r\n",
		"docs/stories/r1.md":         "---\nstatus: blocked\nepic: r\nrepo: app\nkind: code\n---\n\n# r1\n",
		"docs/stories/x1.md":         "---\nstatus: blocked\nepic: x\nkind: code\n---\n\n# x1\n",
		".swarm/state/tab1":          "w1:p1 conductor\n",
	}
	f := newDriveFixture(t, files, driveRow(time.Now(), "tidy", "-", "-", "ok"))
	f.boardInRepo = true
	return f
}

// driveConductorR is herdr's agent list with conduct-r in the project's pane w1:p1, in status.
func driveConductorR(status string) string {
	return `{"result":{"agents":[{"name":"conduct-r","pane_id":"w1:p1","agent_status":"` + status + `"}]}}`
}

// drivePRs is gh pr list's JSON for open PRs of repo on heads, numbered from 1.
func drivePRs(repo string, heads ...string) string {
	var prs []string
	for i, h := range heads {
		prs = append(prs, fmt.Sprintf(`{"url":"https://github.com/%s/pull/%d","headRefName":%q,"isCrossRepository":false}`, repo, i+1, h))
	}
	return "[" + strings.Join(prs, ",") + "]"
}

// driveCloseRows are the drive's close lines in f's events.tsv, each as its outcome and on= field.
func driveCloseRows(t *testing.T, f driveFixture) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(f.proj, ".swarm", "events.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, l := range strings.Split(string(b), "\n") {
		if row := strings.Split(l, "\t"); len(row) > 3 && row[1] == driveEvent && row[2] == driveCloseCmd {
			out = append(out, eventsoutcome.Outcome(row)+" on="+eventsoutcome.Fields(row)[driveOnField])
		}
	}
	return out
}

// driveIdleLine is what next's front lines say for f's uncollected conduct-r report, or "".
func driveIdleLine(t *testing.T, f driveFixture) string {
	t.Helper()
	var out, errs bytes.Buffer
	c := &call{stdout: &out, stderr: &errs, frame: f.frame(), store: store.Files{}}
	if code := nextFront(c); code != 0 {
		t.Fatalf("_next-front: exit %d, stderr %q", code, errs.String())
	}
	for _, l := range strings.Split(out.String(), "\n") {
		if strings.HasPrefix(l, "idle: conductor conduct-r has reported (") {
			return l
		}
	}
	return ""
}

// If the drive stops closing a reported conductor whose epic holds nothing open, it never collects
// one. If it matches a PR in the wrong repo (r1's branch in the project's repo, where r1's PRs are not,
// or the finish branch in r1's repo, where no finish PR opens), counts another epic's story PR as its
// own, or reads the project's PRs for a board outside any repo (a notes vault, with no origin), it
// holds a conductor open on nothing. If it stops logging the close, or next keeps its idle: line,
// the lead is told to collect it again. Each case goes red.
func TestDriveCollectsAConductorHoldingNothing(t *testing.T) {
	cases := []struct {
		name        string
		prs         map[string]string
		boardInRepo bool
	}{
		{"PRs in other repos", map[string]string{"o/proj": drivePRs("o/proj", "story/r1", "story/x1"), "o/app": drivePRs("o/app", "board/finish-r")}, true},
		{"a board outside any repo", nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := driveHeldBoard(t)
			f.herdr, f.prs, f.boardInRepo = driveConductorR("idle"), tc.prs, tc.boardInRepo
			if !tc.boardInRepo {
				f.bare = f.proj
			}
			r := f.tick()
			if got := f.log(); !slices.Contains(got, "close conduct-r") {
				t.Errorf("a reported conductor holding nothing open: the tick ran %q, stdout %q, stderr %q; want close conduct-r", got, r.stdout, r.stderr)
			}
			if got, want := driveCloseRows(t, f), []string{"ok on=conduct-r"}; !slices.Equal(got, want) {
				t.Errorf("events.tsv's drive close lines are %q; want %q", got, want)
			}
			if l := driveIdleLine(t, f); l != "" {
				t.Errorf("next still says %q after the drive collected the report", l)
			}
			f.unlocked()
		})
	}
}

// If the drive closes a reported conductor while a story of its epic has an open PR (on its branch, or
// the PR its prs: names), its epic's finish PR is open, or its pane runs a turn (working, or blocked on
// a prompt), the conductor stops watching work still in flight. If it does when herdr or gh cannot be
// read, or a prs: word cannot be read as a PR, an unread hold counts as none. If
// next's idle: line for it goes, the lead is no longer told to collect it. Each case goes red.
func TestDriveLeavesAConductorHoldingWorkOpen(t *testing.T) {
	cases := []struct {
		name, herdr string
		prs         map[string]string
		r1          string // r1's front matter in place of driveHeldBoard's, "" to keep it
	}{
		{"its story's PR", driveConductorR("idle"), map[string]string{"o/app": drivePRs("o/app", "story/r1")}, ""},
		{"its finish PR", driveConductorR("idle"), map[string]string{"o/proj": drivePRs("o/proj", "board/finish-r")}, ""},
		{"a running turn", driveConductorR("working"), nil, ""},
		{"a turn blocked on a prompt", driveConductorR("blocked"), nil, ""},
		{"herdr unread", "herdr is down", nil, ""},
		{"gh unread", driveConductorR("idle"), map[string]string{"o/app": "not a PR list"}, ""},
		{"the PR its prs: names", driveConductorR("idle"), map[string]string{"o/lib": drivePRs("o/lib", "combined")},
			"status: review\nepic: r\nrepo: app\nprs: [https://github.com/o/lib/pull/1]\nkind: code"},
		{"a prs: word that is no PR URL", driveConductorR("idle"), nil, "status: review\nepic: r\nrepo: app\nprs: soon\nkind: code"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := driveHeldBoard(t)
			f.herdr, f.prs = tc.herdr, tc.prs
			if tc.r1 != "" {
				if err := os.WriteFile(filepath.Join(f.proj, "docs", "stories", "r1.md"), []byte("---\n"+tc.r1+"\n---\n\n# r1\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			r := f.tick()
			if got := f.log(); slices.Contains(got, "close conduct-r") || len(driveCloseRows(t, f)) != 0 {
				t.Errorf("a reported conductor holding %s: the tick ran %q and logged %q; want no close", tc.name, got, driveCloseRows(t, f))
			}
			if strings.Contains(r.stdout, "conduct-r") {
				t.Errorf("a reported conductor holding %s: the tick printed %q; want nothing about it", tc.name, r.stdout)
			}
			if kept, _ := filepath.Glob(filepath.Join(f.proj, ".swarm", "drive", "reports", "*")); len(kept) != 0 {
				t.Errorf("a reported conductor holding %s: the tick kept %q; want no copy until it collects", tc.name, kept)
			}
			if l := driveIdleLine(t, f); l == "" {
				t.Errorf("a reported conductor holding %s: next has no idle: line for its report", tc.name)
			}
			f.unlocked()
		})
	}
}

// driveHolderGh is the holder's gh: every repo has no open PR.
const driveHolderGh = "#!/bin/sh\necho '[]'\n"

// driveHolderGit is the holder's git, which the adapter runs as git -C <dir> <args>: the fixture
// project's origin is on GitHub, it has no story branch, and every other call is the real git's.
// The branch list is answered here, as the real git through macOS's /usr/bin shim can pass stalls'
// 5s bound on a loaded runner, and the holder then lists no ready story and wakes no conductor.
const driveHolderGit = `#!/bin/sh
if [ "$3 $4 $5" = "remote get-url origin" ]; then echo https://github.com/o/r.git; exit 0; fi
if [ "$3" = for-each-ref ]; then exit 0; fi
PATH=/usr/bin:/bin exec git "$@"
`

// driveStartHolder runs a tick of f as its own process, the test binary run as the command, and waits
// until the stub logs form, where bin/block holds it by its command, the form's first word. It returns
// the process, a channel closed once the process has ended, and its stdout and stderr, to read only
// once that channel is closed.
func driveStartHolder(t *testing.T, f driveFixture, form string) (*exec.Cmd, chan struct{}, *bytes.Buffer) {
	t.Helper()
	command, _, _ := strings.Cut(form, " ")
	if err := os.WriteFile(filepath.Join(f.home, "bin", "block"), []byte(command+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// The holder reads herdr through its real adapter: a herdr first on its PATH prints f's list.
	fake := filepath.Join(f.home, "fakebin")
	if err := os.MkdirAll(fake, 0o755); err != nil {
		t.Fatal(err)
	}
	writeExecutable(t, filepath.Join(fake, "herdr"), "#!/bin/sh\necho '"+f.herdrList()+"'\n")
	// Before it collects a report it reads the project's open PRs: its origin through git, then gh.
	writeExecutable(t, filepath.Join(fake, "gh"), driveHolderGh)
	writeExecutable(t, filepath.Join(fake, "git"), driveHolderGit)
	cmd := exec.Command(os.Args[0], "_drive", driveTickArg)
	base := slices.DeleteFunc(os.Environ(), func(kv string) bool {
		return strings.HasPrefix(kv, "SWARMDEV_") || strings.HasPrefix(kv, "PATH=") || strings.HasPrefix(kv, "SWARM_DASH_NOW=")
	})
	cmd.Env = append(base, runMainEnv+"=1", "PATH="+fake+":/usr/bin:/bin", envHome+"="+f.home, envProject+"="+f.proj,
		envBoard+"="+filepath.Join(f.proj, "docs"), envCfgPrefix+"tidy_minutes=60", envCfgPrefix+"queue_minutes=30")
	out := &bytes.Buffer{}
	cmd.Stdout, cmd.Stderr = out, out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait() // its exit is read from ProcessState
		close(exited)
	}()
	t.Cleanup(func() {
		_ = os.WriteFile(filepath.Join(f.home, "bin", "release"), nil, 0o644)
		_ = cmd.Process.Kill()
		<-exited
	})
	for until := time.Now().Add(childWait); !slices.Contains(f.log(), form); {
		select {
		case <-exited:
			t.Fatalf("the holder ended before it ran %s: %s, output %q", form, cmd.ProcessState, out.String())
		case <-time.After(drivePoll):
		}
		if time.Now().After(until) {
			t.Fatalf("the holder did not run %s in %s", form, childWait)
		}
	}
	return cmd, exited, out
}

// If a tick runs anything while a live holder is mid-tick, two ticks act at once; if the holder stops
// freeing its lock, the drive stops for good. Each goes red.
func TestDriveLiveHolder(t *testing.T) {
	f := newDriveFixture(t, map[string]string{".swarm/conduct-r.report.md": "r\n"})
	holder, exited, _ := driveStartHolder(t, f, "tidy --yes")
	before := f.log()
	if r := f.tick(); r.code != 0 || r.stdout != "" || !slices.Equal(f.log(), before) {
		t.Errorf("a tick while the holder is mid-tick: exit %d, stdout %q, ran %q", r.code, r.stdout, f.log()[len(before):])
	}
	if b, err := os.ReadFile(f.pidFile()); err != nil || string(b) != fmt.Sprintf("%d\n", holder.Process.Pid) {
		t.Errorf("mid-tick the pid file holds %q (%v); want the holder's pid", b, err)
	}
	if err := os.WriteFile(filepath.Join(f.home, "bin", "release"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	select {
	case <-exited:
	case <-time.After(childWait):
		t.Fatalf("the holder did not end in %s once released", childWait)
	}
	if code := holder.ProcessState.ExitCode(); code != driveNeedExit {
		t.Errorf("the holder exited %d; want %d, for its report's need line", code, driveNeedExit)
	}
	f.unlocked()
}

// If a tick that takes over from a holder killed mid-tick repeats an action the holder finished, a
// conductor is closed twice; if it does not take over, the drive stops for good; if the holder says
// its need lines only after its forms, a kill in a form loses the report's line for good, since the
// next tick finds the report collected. Each goes red.
func TestDriveKilledHolder(t *testing.T) {
	f := newDriveFixture(t, map[string]string{".swarm/conduct-r.report.md": "r\n"})
	holder, exited, out := driveStartHolder(t, f, "tidy --yes")
	if err := holder.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	// The stub the kill orphaned holds the holder's output open until it is released.
	if err := os.WriteFile(filepath.Join(f.home, "bin", "release"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	<-exited
	if !strings.Contains(out.String(), "need: report: conduct-r reported, kept in ") {
		t.Errorf("the holder killed in its tidy said %q; want the report's need line", out.String())
	}
	if b, err := os.ReadFile(f.pidFile()); err != nil || string(b) != fmt.Sprintf("%d\n", holder.Process.Pid) {
		t.Fatalf("the killed holder left %q (%v) in the pid file; want its pid", b, err)
	}
	before := len(f.log())
	r := f.tick()
	if got := f.log()[before:]; !slices.Equal(got, []string{"reconcile", "unblock", "tidy --yes"}) || r.code != 0 {
		t.Errorf("the tick after a kill: exit %d, ran %q, stdout %q; want reconcile, unblock and the tidy, with no second close", r.code, got, r.stdout)
	}
	f.unlocked()
}

// If a tick killed while its tell lands leaves no line that says so, the tick that takes over sends
// the conductor the same note again: this goes red.
func TestDriveKilledInATell(t *testing.T) {
	board := driveBoard()
	delete(board, ".swarm/conduct-r.report.md")
	f := newDriveFixture(t, board, append(driveBoardRows(), driveRow(time.Now(), "tidy", "-", "-", "ok"))...)
	f.herdr = driveIdleList
	note := "tell conduct-e note " + filepath.Join(f.proj, ".swarm", "drive", "wake.md")
	holder, exited, _ := driveStartHolder(t, f, note)
	if err := holder.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.home, "bin", "release"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	<-exited
	r := f.tick()
	if n := slices.Index(f.log(), note); n < 0 || slices.Contains(f.log()[n+1:], note) {
		t.Errorf("the tick after a kill in the tell ran %q; want no second tell", f.log())
	}
	if want := "need: idle: conductor conduct-e is still idle after the last tick's wake\n"; !strings.HasPrefix(r.stdout, want) {
		t.Errorf("the tick after a kill in the tell printed %q; want it to start %q", r.stdout, want)
	}
	f.unlocked()
}

// If the entry takes another form or option, a typo would run a tick: this goes red.
func TestDriveArguments(t *testing.T) {
	f := newDriveFixture(t, map[string]string{})
	for _, args := range [][]string{nil, {"tock"}, {driveTickArg, "--load"}, {driveTickArg, driveLoadHeld, "x"}} {
		var out, errs bytes.Buffer
		c := &call{args: args, stdout: &out, stderr: &errs, frame: f.frame(), store: store.Files{}}
		if code := driveCmd(c, driveHost{t: t}, stallsRepo{}, driveHerdr{}); code != exitUsage || errs.String() != "swarm: "+driveUsage+"\n" {
			t.Errorf("_drive %q: exit %d, stderr %q; want %d and the usage line", args, code, errs.String(), exitUsage)
		}
	}
	if len(f.log()) != 0 {
		t.Errorf("a usage error ran %q", f.log())
	}
}
