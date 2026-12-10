package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// driveStub is the bin/swarm.sh the drive's tests run each form through. It logs each call's
// arguments, one line a call, to bin/log beside it. A close then logs each kept report it finds
// under .swarm/drive/reports/ as `kept <file>`, and writes the ok close line swarm.sh's main writes
// to events.tsv. A form named on a line of bin/block waits there until bin/release exists.
const driveStub = `#!/usr/bin/env bash
dir="$(dirname "$0")"
echo "$*" >> "$dir/log"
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

// driveHerdr is a herdr whose agent list is list.
type driveHerdr struct {
	iface.AgentRunner
	list string
}

func (h driveHerdr) Agents(time.Duration) ([]byte, error) { return []byte(h.list), nil }

// driveHost is a gh the tick must not read: no fixture story has a findings file.
type driveHost struct{ t *testing.T }

func (h driveHost) Run(_ context.Context, args ...string) iface.GhResult {
	h.t.Errorf("gh was run: %q", args)
	return iface.GhResult{Exit: 1}
}

// driveFixture is a project and the plugin root whose bin/swarm.sh is driveStub.
type driveFixture struct {
	t          *testing.T
	home, proj string
	herdr      string // herdr's agent list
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
	if err := os.WriteFile(filepath.Join(f.home, "bin", "swarm.sh"), []byte(driveStub), 0o755); err != nil {
		t.Fatal(err)
	}
	return f
}

// frame is the fixture's frame, as bin/swarm.sh hands it over.
func (f driveFixture) frame() frame {
	return frame{home: f.home, project: f.proj, board: filepath.Join(f.proj, "docs"),
		settings: []setting{{key: "queue_minutes", value: "30"}, {key: "tidy_minutes", value: "60"}}}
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
	code := driveCmd(c, driveHost{f.t}, stallsRepo{}, driveHerdr{list: f.herdr})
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
// stories all gone, and epic e active with story s ready, whose conductor conduct-e runs in pane w1:p1.
func driveBoard() map[string]string {
	return map[string]string{
		".swarm/conduct-r.report.md": "r merged everything\n",
		"docs/epics/f.md":            "---\nstatus: active\n---\n\n# f\n",
		"docs/epics/e.md":            "---\nstatus: active\n---\n\n# e\n",
		"docs/stories/s.md":          "---\nstatus: ready\nepic: e\nkind: code\n---\n\n# s\n",
		".swarm/state/tab1":          "w1:p1 conductor\n",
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

// If --load-held stops holding the wake, holds anything else, or holds it with no need line saying so,
// this goes red.
func TestDriveLoadHeldDropsTheWake(t *testing.T) {
	board := driveBoard()
	delete(board, ".swarm/conduct-r.report.md")
	f := newDriveFixture(t, board, append(driveBoardRows(), driveRow(time.Now(), "tidy", "-", "-", "ok"))...)
	f.herdr = driveIdleList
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
			driveRow(now, "drive", "tell", "-", outcome+" ~~ on=conduct-e"))
		f := newDriveFixture(t, board, rows...)
		f.herdr = driveIdleList
		f.tick()
		if told := slices.ContainsFunc(f.log(), func(l string) bool { return strings.HasPrefix(l, note) }); told == woken {
			t.Errorf("after a %s tell the tick ran %q; want the note sent again: %v", outcome, f.log(), !woken)
		}
		f.unlocked()
	}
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
	if err := os.WriteFile(filepath.Join(fake, "herdr"), []byte("#!/bin/sh\necho '"+f.herdr+"'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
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
		if code := driveCmd(c, driveHost{t}, stallsRepo{}, driveHerdr{}); code != exitUsage || errs.String() != "swarm: "+driveUsage+"\n" {
			t.Errorf("_drive %q: exit %d, stderr %q; want %d and the usage line", args, code, errs.String(), exitUsage)
		}
	}
	if len(f.log()) != 0 {
		t.Errorf("a usage error ran %q", f.log())
	}
}
