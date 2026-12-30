package dataset

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// The answers below are what dataset.py's own lines gave for the same text, run once with python3
// 3.14.7 (2026-12-08): rows from SWARM_ROWS, the stories and newest PR from SWARM_PRS, and the
// project from <findings>. They are written out, so the test starts no python3.

// If ReadRows stops splitting lines as str.splitlines does (\r\n, \x1c, U+0085, \v, U+2028 and a
// last \r, but not a lone 0x85 byte, which Python reads as a surrogate), stops taking the later of
// two columns of one name, or keeps a value past the header's columns, this goes red.
func TestReadRows(t *testing.T) {
	got := ReadRows("slug\tcost\tslug2\tcost\r\na\t1\tx\t2\tspare\x1cb\n\nc\u2028d\t5\u0085e\x0bf\x85g\r")
	want := []map[string]string{
		{"slug": "a", "cost": "2", "slug2": "x"}, {"slug": "b"}, {"slug": ""}, {"slug": "c"},
		{"slug": "d", "cost": "5"}, {"slug": "e"}, {"slug": "f\x85g"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ReadRows gave %q; want %q", got, want)
	}
	if got := ReadRows(""); len(got) != 0 {
		t.Errorf("ReadRows of an empty SWARM_ROWS gave %q; want no rows", got)
	}
	if got := ReadRows("slug\tcost\n"); len(got) != 0 {
		t.Errorf("ReadRows of a header alone gave %q; want no rows", got)
	}
}

// If ReadPRs keeps a line of five or seven fields or one with no mergedAt, takes a later line's
// repo, stops reading a doubled backslash as one or an empty headline field as none, or Newest stops
// taking the first of two PRs that merged at one time, this goes red.
func TestReadPRs(t *testing.T) {
	got := ReadPRs("s\t/r1\tu1\t2026-01-02\tm1\th1\x01a \\\\ b\x01\n" +
		"s\t/r2\tu2\t2026-01-03\t\t\n" +
		"t\t\tu3\t2026-01-01\t\th\r\n" +
		"s\t/r3\tu4\t2026-01-03\tm4\tx\n" +
		"u\t\tu5\t\t\t\n" +
		"v\t\tu6\t2026\t\n" +
		"w\t\tu7\t2026\t\t\t\n")
	want := []StoryPRs{
		{Slug: "s", Repo: "/r1", PRs: []MergedPR{
			{URL: "u1", MergedAt: "2026-01-02", Merge: "m1", Heads: []string{"h1", `a \ b`, ""}},
			{URL: "u2", MergedAt: "2026-01-03"},
			{URL: "u4", MergedAt: "2026-01-03", Merge: "m4", Heads: []string{"x"}},
		}},
		{Slug: "t", PRs: []MergedPR{{URL: "u3", MergedAt: "2026-01-01", Heads: []string{"h"}}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ReadPRs gave %+v; want %+v", got, want)
	}
	for i, url := range []string{"u2", "u3"} {
		if n := got[i].Newest(); n.URL != url {
			t.Errorf("%s's newest PR is %s; want %s", got[i].Slug, n.URL, url)
		}
	}
}

// If BuildsOf drops a build of the slug, keeps another slug's, or passes a row with no slug column,
// where dataset.py raised KeyError, this goes red.
func TestBuildsOf(t *testing.T) {
	rows := []map[string]string{{"slug": "a", "n": "1"}, {"slug": "b"}, {"slug": "a", "n": "2"}}
	got, err := BuildsOf(rows, "a")
	if want := []map[string]string{rows[0], rows[2]}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("BuildsOf gave %q, %v; want %q", got, err, want)
	}
	if _, err := BuildsOf(append(rows, map[string]string{"n": "3"}), "a"); err == nil {
		t.Error("BuildsOf passed a row with no slug column")
	}
}

// If ProjectOf stops reading the folder two above findings.tsv as os.path.dirname does twice, this
// goes red.
func TestProjectOf(t *testing.T) {
	for in, want := range map[string]string{
		"/p/.swarm/findings.tsv": "/p", "findings.tsv": "", "/findings.tsv": "/", "a//b//f": "a", "/a/": "/",
	} {
		if got := ProjectOf(in); got != want {
			t.Errorf("ProjectOf(%q) = %q; want %q", in, got, want)
		}
	}
}

// If Run writes the file when a story's record fails (here a build row with no tells_findings
// column, where dataset.py raised KeyError), the last run's file changes; this goes red. Any write
// would change it, as it holds compact JSON, which Write spaces out, and a line Write drops.
func TestRunFailsBeforeWrite(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "dataset.jsonl")
	last := "{\"slug\":\"old\"}\nnot json\n"
	if err := os.WriteFile(out, []byte(last), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	d := Dataset{
		Records: Records{Store: store.Files{}, Paths: Paths{Agents: filepath.Join(dir, "agents.tsv"),
			Events: filepath.Join(dir, "events.tsv"), Projects: dir, Archive: dir, Project: dir, Out: out}},
		Git: NewGit(git.Repo{}, store.Files{}, &stderr), Board: dir, Stdout: &stdout,
	}
	err := d.Run("slug\tpr\na\tu1\n", "a\t\tu1\t2026-01-01\t\t\n")
	if err == nil || !strings.Contains(err.Error(), "tells_findings") {
		t.Errorf("Run gave %v; want an error naming tells_findings", err)
	}
	if data, _ := os.ReadFile(out); string(data) != last || stdout.Len() != 0 {
		t.Errorf("Run left %q and printed %q; want %q and nothing", data, stdout.String(), last)
	}
}

// If Write stops writing <out>.tmp with Python's open(..., "w") and renaming it over <out> (with
// os.CreateTemp, say, which makes it 0600), dataset.jsonl's mode drifts from the one dataset.py gave
// it: a new file's, 0666 before the umask. A new file written the same way here is the reference, so
// the test holds under any umask. It also goes red if the .tmp file is left behind.
func TestWriteKeepsPythonMode(t *testing.T) {
	dir := t.TempDir()
	out, ref := filepath.Join(dir, "dataset.jsonl"), filepath.Join(dir, "ref")
	if err := os.WriteFile(ref, nil, 0o666); err != nil {
		t.Fatal(err)
	}
	r := Records{Store: store.Files{}, Paths: Paths{Out: out}}
	if _, err := r.Write(nil); err != nil {
		t.Fatal(err)
	}
	got, err := os.Stat(out)
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.Stat(ref)
	if err != nil {
		t.Fatal(err)
	}
	if got.Mode().Perm() != want.Mode().Perm() {
		t.Errorf("dataset.jsonl's mode is %v; want %v, a new file's", got.Mode().Perm(), want.Mode().Perm())
	}
	if _, err := os.Stat(out + ".tmp"); err == nil {
		t.Error("Write left dataset.jsonl.tmp behind")
	}
}

// If was_easy stops checking any part of rule 1 (one build, at most one findings round, no rework, a
// diff under EasyMaxLines lines), or stops giving nil where only an unknown rework or diff could
// decide it, this goes red. No case under testdata/records has a story that its rounds alone decide, so
// this is the check that catches the rounds part going. The answers are dataset.py's was_easy's.
func TestWasEasyRule(t *testing.T) {
	lines := func(n int) *int { return &n }
	for _, c := range []struct {
		builds, rounds int
		rework         any
		lines          *int
		want           any
	}{
		{1, 0, false, lines(10), true},
		{1, 1, false, lines(EasyMaxLines - 1), true},
		{1, 2, false, lines(10), false},
		{2, 0, false, lines(10), false},
		{0, 0, false, lines(10), false},
		{1, 0, true, lines(10), false},
		{1, 0, false, lines(EasyMaxLines), false},
		{1, 0, nil, lines(10), nil},
		{1, 0, false, nil, nil},
		{1, 2, nil, nil, false},
	} {
		if got := WasEasy(c.builds, c.rounds, c.rework, c.lines); got != c.want {
			t.Errorf("WasEasy(%d builds, %d rounds, rework %v, lines %v) = %v; want %v", c.builds, c.rounds, c.rework,
				c.lines, got, c.want)
		}
	}
}
