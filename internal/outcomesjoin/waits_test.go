package outcomesjoin

import (
	"fmt"
	"io/fs"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// t0 is the scene's zero time; at(m) is m minutes after it, as events.tsv writes a time.
var t0 = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

func at(m int) string { return t0.Add(time.Duration(m) * time.Minute).Format("2006-01-02T15:04:05Z") }

// secsAt is at(m) in epoch seconds, as the waits hold a time.
func secsAt(m int) float64 { return float64(t0.Unix() + int64(m)*60) }

// The scene's paths and names.
const (
	eventsPath  = "/p/.swarm/events.tsv"
	backlogName = "conduct-backlog-proj-ab12"
	pr1         = "https://github.com/o/r/pull/1"
	pr2         = "https://github.com/o/r/pull/2"
	pr3         = "https://github.com/o/r/pull/3"
	pr4         = "https://github.com/o/r/pull/4"
	pr5         = "https://github.com/O/R/pull/5"
	pr6         = "https://github.com/o/r/pull/6"
)

// reportMtimes is the report files beside the events log: the e3 run ends by its report file alone,
// and the backlog's file is one of its run ends. A half second shows the mtime keeps its fraction.
var reportMtimes = map[string]time.Time{
	"/p/.swarm/conduct-e3.report.md":      t0.Add(10*time.Minute + 500*time.Millisecond),
	"/p/.swarm/conduct-backlog.report.md": t0.Add(90 * time.Minute),
}

// scenePRs is each slug's PRs as the meta gives them: one-open had one PR open at its bare-ok
// review, two-open had two.
var scenePRs = map[string][]PRTimes{
	"one-open": {{URL: pr1, Created: at(0), Closed: at(100)}, {URL: pr2, Created: at(200)}},
	"two-open": {{URL: pr3, Created: at(0)}, {URL: pr4, Created: at(10)}, {URL: pr6, Created: ""}},
}

// sceneEvents is events.tsv. Some lines end \r\n or \r, and one slug carries a byte that is not
// UTF-8, which the read drops.
func sceneEvents() []byte {
	ev := func(m int, cmd, target, outcome string) string {
		return strings.Join([]string{at(m), cmd, target, "%1", outcome}, "\t")
	}
	lines := []string{
		ev(-5, "conduct", "e1", "ok"),
		ev(30, "unblock", "held-plain", "ok"),
		ev(0, "conduct", "e2", "ok"),
		ev(5, "unblock", "after-close", "ok"),
		ev(10, "close", "conduct-e2", "ok"),
		ev(0, "conduct", "e3", "ok"),
		ev(1, "unblock", "after-report-file", "ok"),
		ev(0, "conduct", "e4", "ok"),
		ev(1, "unblock", "after-report-event", "ok"),
		ev(12, "report", "e4", "ok ("+at(10)+")"),
		ev(0, "conduct", "--backlog", "ok"),
		ev(1, "unblock", "bl-old", "ok"),
		ev(10, "close:retire", "conduct-backlog", "ok"),
		ev(30, "conduct", "--backlog", "ok"),
		ev(31, "unblock", "bl-new", "ok"),
		ev(40, "close", backlogName, "ok"),
		ev(60, "conduct", "--backlog", "ok"),
		ev(65, "unblock", "bl-open", "ok"),
		ev(80, "report", "backlog", "ok ("+at(80)+")"),
		ev(30, "unblock", "late-ready", "ok"),
		ev(2, "unblock", "not-ok", "failed: no story"),
		ev(3, "unblock", "not-ok", "okay"),
		ev(50, "review", "one-open", "ok"),
		ev(50, "review", "two-open", "ok"),
		ev(55, "review", "named", "ok ("+pr5+" "+pr6+")"),
		ev(56, "review", "named", "failed ("+pr1+")"),
		ev(5, "review-agent", "rounds", "ok"),
		ev(30, "review-agent:next", "rounds", "ok (round 2)"),
		ev(45, "review-agent", "rounds", "ok (round x)"),
		ev(60, "review-agent", "rounds", "ok"),
		at(70) + "\treview-agent\trounds\t%1",
		"not a time\tunblock\tbad-time\t%1\tok",
	}
	text := strings.Join(lines, "\n") + "\r\n" +
		ev(4, "unblock", "cr\xffslug", "ok") + "\r" +
		ev(6, "unblock", "cr-only", "ok") + "\n"
	return []byte(text)
}

// commit is one commit of the board log as git log -p --format=%x01%ct prints it.
func commit(m int, path, status string) string {
	return fmt.Sprintf("\x01%d\n\ndiff --git a/%s b/%s\nindex 1111111..2222222 100644\n--- a/%s\n+++ b/%s\n@@ -3 +3 @@\n-status: draft\n+status:  %s \n",
		int64(secsAt(m)), path, path, path, path, status)
}

// sceneBoard is the board log: blocked-before-start is readied, then blocked, before its build; a
// status line in epics/ still counts, as the parse itself keeps any file the log shows; one after a
// deleted file's +++ /dev/null counts for no story.
func sceneBoard() string {
	return commit(0, "stories/blocked-before-start.md", "ready") +
		commit(10, "stories/blocked-before-start.md", "blocked") +
		commit(-60, "stories/held-run-later.md", "ready") +
		commit(0, "epics/outside.md", "ready") +
		fmt.Sprintf("\x01%d\n\ndiff --git a/stories/gone.md b/stories/gone.md\n--- a/stories/gone.md\n+++ /dev/null\n+status: ready\n", int64(secsAt(0)))
}

// statStore is a Store whose Stat knows the report files and the events log, and whose ReadFile
// gives the events log; every other path is missing.
type statStore struct {
	iface.Store
	files map[string]time.Time
	body  []byte
}

type fakeInfo struct {
	fs.FileInfo
	mod time.Time
}

func (i fakeInfo) ModTime() time.Time { return i.mod }

func (s statStore) Stat(path string) (fs.FileInfo, error) {
	if m, ok := s.files[path]; ok {
		return fakeInfo{mod: m}, nil
	}
	if path == eventsPath && s.body != nil {
		return fakeInfo{}, nil
	}
	return nil, &fs.PathError{Op: "stat", Path: path, Err: fs.ErrNotExist}
}

func (s statStore) ReadFile(path string) ([]byte, error) {
	if path == eventsPath && s.body != nil {
		return s.body, nil
	}
	return nil, &fs.PathError{Op: "open", Path: path, Err: fs.ErrNotExist}
}

// scene reads the scene as the join would: the events log through the store, the board log, and
// the ok lines.
func scene(t *testing.T) (*Waits, [][]string) {
	t.Helper()
	st := statStore{files: reportMtimes, body: sceneEvents()}
	rows, err := ReadEvents(st, eventsPath)
	if err != nil {
		t.Fatal(err)
	}
	w := NewWaits(st, eventsPath, backlogName)
	if err := w.ReadBoard(sceneBoard()); err != nil {
		t.Fatal(err)
	}
	w.ReadOKLines(rows)
	return w, rows
}

// Each want below is what outcomes_join.py's own functions gave over this scene (the PR shows the
// run). If Held stops honouring a block between a ready and the start, blocked-before-start goes
// red; if a run's end by a close, a report event or the report file is dropped, the after-* rows go
// red; if the backlog's old or new name stops counting, bl-old or bl-new does.
func TestHeldAndReadyWait(t *testing.T) {
	w, _ := scene(t)
	cases := []struct {
		slug, epic, start string
		held, readyWait   string
	}{
		{"blocked-before-start", "e1", at(20), "", ""},
		{"held-plain", "e1", at(45), "15", "15"},
		{"held-run-later", "e1", at(5), "10", "65"},
		{"after-close", "e2", at(20), "0", "15"},
		{"after-report-file", "e3", at(20), "0", "19"},
		{"after-report-event", "e4", at(20), "0", "19"},
		{"bl-old", "", at(20), "0", "19"},
		{"bl-new", "", at(50), "0", "19"},
		{"bl-open", "", at(70), "5", "5"},
		{"late-ready", "e1", at(10), "", "0"},
		{"not-ok", "e1", at(10), "", ""},
		{"bad-time", "e1", at(10), "", ""},
		{"outside", "e1", at(10), "10", "10"},
		{"gone", "e1", at(10), "", ""},
		{"crslug", "e1", at(10), "6", "6"},
		{"cr-only", "e1", at(10), "4", "4"},
		{"held-plain", "e1", "not a time", "", ""},
		{"held-plain", "no-run", at(45), "0", "15"},
	}
	for _, c := range cases {
		if got := w.Held(c.slug, c.epic, c.start); got != c.held {
			t.Errorf("Held(%q, %q, %q) = %q, want %q", c.slug, c.epic, c.start, got, c.held)
		}
		if got := w.ReadyWait(c.slug, c.start); got != c.readyWait {
			t.Errorf("ReadyWait(%q, %q) = %q, want %q", c.slug, c.start, got, c.readyWait)
		}
	}
}

// If RunEnds drops the report file's mtime, a close, or the backlog's old or new name, this goes red.
func TestRunEnds(t *testing.T) {
	w, _ := scene(t)
	cases := []struct {
		epic string
		want []float64
	}{
		{"e2", []float64{secsAt(10)}},
		{"e3", []float64{secsAt(10) + 0.5}},
		{"e4", []float64{secsAt(10)}},
		{"", []float64{secsAt(10), secsAt(40), secsAt(80), secsAt(90)}},
		{"e1", nil},
	}
	for _, c := range cases {
		if got := w.RunEnds(c.epic); !reflect.DeepEqual(got, c.want) {
			t.Errorf("RunEnds(%q) = %v, want %v", c.epic, got, c.want)
		}
	}
}

// If a bare-ok review with two open PRs goes to one of them, or one with a single open PR goes to
// none, or a named review loses a PR it names, this goes red.
func TestNamedReviews(t *testing.T) {
	_, rows := scene(t)
	want := map[string][]string{
		"o/r#1": {"review=" + at(50)},
		"o/r#5": {"review=" + at(55)},
		"o/r#6": {"review=" + at(55)},
	}
	if got := NamedReviews(rows, scenePRs); !reflect.DeepEqual(got, want) {
		t.Errorf("NamedReviews = %v, want %v", got, want)
	}
}

// If GreenToReview counts a round that started before the head went green or before the PR opened,
// or one after the PR closed, this goes red.
func TestGreenToReview(t *testing.T) {
	w, _ := scene(t)
	green := func(m int) *float64 { g := secsAt(m); return &g }
	cases := []struct {
		pr    PRTimes
		green *float64
		want  string
	}{
		{PRTimes{Created: at(0), Closed: at(50)}, green(20), "10"},
		{PRTimes{Created: at(0)}, green(31), "29"},
		{PRTimes{Created: at(0), Closed: at(50)}, green(31), ""},
		{PRTimes{Created: at(25)}, green(20), "5"},
		{PRTimes{Created: "", Closed: ""}, green(4), "1"},
		{PRTimes{Created: at(0)}, nil, ""},
	}
	for _, c := range cases {
		if got := w.GreenToReview("rounds", c.pr, c.green); got != c.want {
			t.Errorf("GreenToReview(rounds, %+v, %v) = %q, want %q", c.pr, c.green, got, c.want)
		}
	}
}

// If the board parse stops keeping a status line outside stories/, or keeps one after +++ /dev/null,
// or ReadEvents reads a missing log as an error, this goes red.
func TestReadBoardAndEvents(t *testing.T) {
	w, _ := scene(t)
	if got, want := w.ReadyAt["outside"], []float64{secsAt(0)}; !reflect.DeepEqual(got, want) {
		t.Errorf("ReadyAt[outside] = %v, want %v", got, want)
	}
	if got := w.ReadyAt["gone"]; got != nil {
		t.Errorf("ReadyAt[gone] = %v, want none", got)
	}
	rows, err := ReadEvents(statStore{}, eventsPath)
	if rows != nil || err != nil {
		t.Errorf("ReadEvents(missing) = %v, %v, want no rows and no error", rows, err)
	}
	if err := NewWaits(statStore{}, eventsPath, "").ReadBoard(commit(0, "stories/x.md", "ready")[:1] + "soon\n+++ b/stories/x.md\n+status: ready\n"); err == nil {
		t.Error("ReadBoard over a commit time that is no number gave no error, where Python stops")
	}
}
