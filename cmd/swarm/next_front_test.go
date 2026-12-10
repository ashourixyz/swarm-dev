package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/drive"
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
