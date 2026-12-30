package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/drive"
	"github.com/redscaresu/swarm-dev/internal/leadfile"
	"github.com/redscaresu/swarm-dev/internal/next"
)

// TestNextFrontReports is which reports the idle lines read, and under which conductor's name. If
// someone names the backlog's conductor conduct-backlog (its close in events.tsv names
// conductor_name backlog, so it would never count as collected), lists only the board's epics (a
// finished epic's file leaves the board before its conductor reports), reads a file that is no
// report, or loses a report's time, this goes red.
func TestNextFrontReports(t *testing.T) {
	p := t.TempDir()
	at := time.Date(2026, 12, 7, 17, 34, 5, 0, time.UTC)
	for _, rel := range []string{"conduct-e.report.md", "conduct-gone.report.md", "conduct-backlog.report.md",
		"conduct-e.report.md.tmp", "conduct-.report.md", "conduct-e.md", "x-conduct-f.report.md"} {
		f := filepath.Join(p, ".swarm", rel)
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte("report\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(f, at, at); err != nil {
			t.Fatal(err)
		}
	}
	c := &call{frame: frame{project: p, board: filepath.Join(p, "docs")}, store: store.Files{}}
	var got []string
	reports, err := c.nextFrontReports()
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range reports {
		got = append(got, r.Conductor+" "+filepath.Base(r.File)+" "+r.Time.UTC().Format(time.RFC3339))
	}
	want := []string{
		drive.BacklogConductor(p) + " conduct-backlog.report.md 2026-12-07T17:34:05Z",
		"conduct-e conduct-e.report.md 2026-12-07T17:34:05Z",
		"conduct-gone conduct-gone.report.md 2026-12-07T17:34:05Z",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("nextFrontReports = %q, want %q", got, want)
	}
}

// TestNextFrontReportsNoFolder: a project with no .swarm has no reports, and no error. If someone
// fails the list on a missing folder, next on a new project warns and loses its front lines.
func TestNextFrontReportsNoFolder(t *testing.T) {
	c := &call{frame: frame{project: t.TempDir()}, store: store.Files{}}
	if r, err := c.nextFrontReports(); err != nil || len(r) != 0 {
		t.Errorf("nextFrontReports = %v, %v; want none and no error", r, err)
	}
}

// TestNextFrontReportedEitherName: the drive closes a long epic's conductor by its full
// conduct-<epic>, and a lead by the cut agent_name gives. If either close stops counting as a collect,
// the report reads as waiting for good, and the epic never gets its conduct or finish line; if a
// close of another conductor, or one before the report, counts, a report waiting on the lead is hidden.
func TestNextFrontReportedEitherName(t *testing.T) {
	const epic = "a-long-epic-slug-past-the-name-cut"
	at := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	full, cut := "conduct-"+epic, next.FrontConductor(epic)
	if cut == full {
		t.Fatalf("the cut of %s is the full name: pick a longer slug", full)
	}
	row := func(when time.Time, name string) string {
		return when.Format(nextFrontReportTime) + "\tclose\t" + name + "\t-\tok\n"
	}
	for _, c := range []struct {
		name, events string
		want         bool
	}{
		{"no close", "", true},
		{"a close under the full name", row(at.Add(time.Minute), full), false},
		{"a close under the cut name", row(at.Add(time.Minute), cut), false},
		{"a full-name close before the report", row(at.Add(-time.Minute), full), true},
		{"another conductor's close", row(at.Add(time.Minute), full+"-x"), true},
	} {
		p := t.TempDir()
		report := filepath.Join(p, ".swarm", "conduct-"+epic+".report.md")
		if err := os.MkdirAll(filepath.Dir(report), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(report, []byte("report\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(report, at, at); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(p, ".swarm", "events.tsv"), []byte(c.events), 0o644); err != nil {
			t.Fatal(err)
		}
		cl := &call{frame: frame{project: p, board: filepath.Join(p, "docs")}, store: store.Files{}}
		if got := cl.nextFrontReported(epic); got != c.want {
			t.Errorf("%s: nextFrontReported = %v, want %v", c.name, got, c.want)
		}
	}
}

// nextFrontOut is a stdout the test reads while next still writes to it.
type nextFrontOut struct {
	mu  sync.Mutex
	got bytes.Buffer
}

func (o *nextFrontOut) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.got.Write(p)
}

func (o *nextFrontOut) text() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.got.String()
}

// TestNextFrontBeforeHerdr: herdr's agent list hangs until the test has read next's stdout, which by then
// holds the front lines and no more: the conduct line for an epic with no conductor, the held line and the
// idle line for a report no close collected. If someone prints them after the list's read, keeps them back
// until next ends, has one of them ask herdr first, or reads no events, so that a report a close collected
// gets a line too, this goes red.
func TestNextFrontBeforeHerdr(t *testing.T) {
	fx := nextArmsSetup(t)
	closeTestWrite(t, fx.root+"/bin/herdr", `#!/bin/sh
echo "$*" >> "$NEXT_ARMS_ROOT/herdr.log"
[ "$1 $2" = "agent list" ] || exit 1
: > "$NEXT_ARMS_ROOT/list.started"
n=0
while [ ! -e "$NEXT_ARMS_ROOT/list.end" ] && [ $n -lt 1200 ]; do sleep 0.05; n=$((n + 1)); done
exit 1
`)
	report, collected := fx.proj+"/.swarm/conduct-nf-r.report.md", fx.proj+"/.swarm/conduct-nf-c.report.md"
	for path, body := range map[string]string{
		fx.proj + "/docs/epics/nf-e.md":              "---\nstatus: active\n---\n",
		fx.proj + "/docs/epics/nf-r.md":              "---\nstatus: done\n---\n",
		fx.proj + "/docs/stories/nf-s.md":            "---\nstatus: ready\nkind: code\nepic: nf-e\n---\n",
		fx.proj + "/docs/stories/nf-h.md":            "---\nstatus: ready\nkind: lead\nepic: nf-e\n---\n",
		fx.proj + "/.swarm/board-state/stories/nf-h": "held_for: paused\n",
		report: "report\n", collected: "report\n",
	} {
		nextArmsWrite(t, path, body)
	}
	at := time.Date(2026, 12, 7, 17, 34, 5, 0, time.UTC)
	for path, when := range map[string]time.Time{report: at, collected: at.AddDate(0, -1, 0)} {
		if err := os.Chtimes(path, when, when); err != nil {
			t.Fatal(err)
		}
	}
	nextArmsEvent(t, fx, "close", "conduct-nf-c", "ok") // on 2026-12-01, after its report and before the other's
	for name, v := range map[string]string{"PATH": fx.root + "/bin:" + os.Getenv("PATH"), "NEXT_ARMS_ROOT": fx.root,
		nextEnvHerdr: nextHerdrOn, nextEnvSeconds: "240", nextEnvTmp: fx.root, leadfile.EnvSession: "", nextCacheEnv: nextCacheOff} {
		t.Setenv(name, v)
	}
	var out nextFrontOut
	c := &call{stdin: strings.NewReader(""), stdout: &out, stderr: io.Discard, store: store.Files{},
		frame: frame{home: fx.root + "/no-home", project: fx.proj, board: fx.proj + "/docs", boardRel: "docs/", boardInRepo: true,
			agentNameMax: "32", agentKinds: "code docs chore", env: statusArmsFrameEnv(fx), eventsLog: fx.proj + "/.swarm/events.tsv"}}
	ended := make(chan int, 1)
	go func() { ended <- nextCmd(c) }()
	started := func() bool { _, err := os.Stat(fx.root + "/list.started"); return err == nil }
	for end := time.Now().Add(30 * time.Second); !started() && time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
	}
	early, calls := out.text(), nextArmsHerdrCalls(t, fx)
	nextArmsWrite(t, fx.root+"/list.end", "")
	code := <-ended

	front := "conduct nf-e\nheld nf-h (paused), exit: swarm.sh reset nf-h <reason>\n" +
		"idle: conductor conduct-nf-r has reported (2026-12-07T17:34:05Z), exit: read " + report + " and relay it, then swarm.sh close conduct-nf-r\n"
	if early != front || !reflect.DeepEqual(calls, []string{"agent list"}) {
		t.Errorf("while herdr's list hung: stdout %q after herdr calls %q; want %q after the list alone", early, calls, front)
	}
	if want := front + "conduct nf-e\nnf-s is ready in the active epic nf-e\n"; code != 0 || !strings.HasPrefix(out.text(), want) {
		t.Errorf("next exited %d, stdout %q; want 0, and %q first", code, out.text(), want)
	}
}
