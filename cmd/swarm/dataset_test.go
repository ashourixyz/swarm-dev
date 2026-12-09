package main

import (
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// dsTestWrite writes data to path, making its folder.
func dsTestWrite(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

// dsTestGzip is data gzipped, as close's copy of a session log holds it.
func dsTestGzip(t *testing.T, data string) string {
	t.Helper()
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	if _, err := w.Write([]byte(data)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// If _dataset runs with the wrong number of arguments, runs on with SWARM_ROWS unset (where
// dataset.py raised KeyError), or exits 0 there, this goes red.
func TestDatasetEntryEdges(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "dataset.jsonl")
	for _, n := range []int{0, 6, 8} {
		got := runFixture(t, handoff("", ""), "", append([]string{"_dataset"}, make([]string, n)...)...)
		// Written out here, not taken from dataset.go, so a change there goes red.
		line := "swarm: _dataset takes <board> <agents> <events> <findings> <projects> <archive> <out>, and was given " +
			strconv.Itoa(n) + " argument(s)\n"
		if got.code != exitUsage || got.stdout != "" || got.stderr != line {
			t.Errorf("_dataset with %d arguments: code %d, stdout %q, stderr %q; want %d, nothing, %q", n,
				got.code, got.stdout, got.stderr, exitUsage, line)
		}
	}
	t.Setenv("SWARM_PRS", "")
	if err := os.Unsetenv("SWARM_ROWS"); err != nil {
		t.Fatal(err)
	}
	got := runFixture(t, handoff("", ""), "", "_dataset", dir, dir, dir, dir+"/.swarm/findings.tsv", dir, dir, out)
	if want := "swarm: _dataset: SWARM_ROWS is not set\n"; got.code != datasetFailed || got.stdout != "" || got.stderr != want {
		t.Errorf("_dataset with SWARM_ROWS unset: code %d, stdout %q, stderr %q; want %d, nothing, %q",
			got.code, got.stdout, got.stderr, datasetFailed, want)
	}
	if _, err := os.Stat(out); err == nil {
		t.Errorf("_dataset with SWARM_ROWS unset wrote %s", out)
	}
}

// TestDatasetEntryArgs runs _dataset over two stories of a project with no git, so each argument
// shows in the file: the board's story text (<board>), the planner model of a lead in agents.tsv
// (<agents>) whose log is in <projects> for one epic and only in <archive> for the other, an
// escalation (<events>), a touches entry whose repo: is the project folder two above <findings>,
// and a last run's line (<out>). SWARM_PRS's two stories and SWARM_ROWS' builds give each its PR,
// cost and model. If the entry hands a reader the wrong argument, or reads the wrong variable, a
// value goes missing and this goes red.
func TestDatasetEntryArgs(t *testing.T) {
	dir := t.TempDir()
	proj, board := filepath.Join(dir, "proj"), filepath.Join(dir, "proj", "docs")
	out := filepath.Join(proj, ".swarm", "dataset.jsonl")
	for slug, epic := range map[string]string{"a": "e1", "b": "e2"} {
		dsTestWrite(t, filepath.Join(board, "stories", slug+".md"),
			"---\nkind: code\nepic: "+epic+"\ntouches: [proj: src/"+slug+".txt]\n---\n\n# "+slug+"\n")
	}
	dsTestWrite(t, filepath.Join(dir, "agents.tsv"),
		"2026-09-01\tlead\tlead\tclaude\topus\thigh\tl1\n2026-09-01\tlead\tlead\tclaude\tsonnet\thigh\tl2\n")
	dsTestWrite(t, filepath.Join(dir, "projects", "p", "l1.jsonl"), "{\"message\":\"write .swarm/e1/lead.json\"}\n")
	dsTestWrite(t, filepath.Join(dir, "archive", "lead-l2.jsonl.gz"), dsTestGzip(t, "{\"message\":\"write .swarm/e2/lead.json\"}\n"))
	dsTestWrite(t, filepath.Join(dir, "events.tsv"), "2026-09-02T10:00:00Z\tescalate\tb\tw:1\tok (attempt 2)\n")
	dsTestWrite(t, out, "{\"slug\": \"old\", \"results\": {\"merged_at\": \"2026-08-01T00:00:00Z\"}}\n")
	t.Setenv("SWARM_ROWS", "date\tslug\tmodel\tcost_usd\ttells_findings\tfindings_fixed\tpr\tstarted\n"+
		"2026-09-02\ta\topus\t1.25\t1\t0\thttps://github.com/o/r/pull/1\t2026-09-02T10:00:00Z\n"+
		"2026-09-02\tb\tsonnet\t0.5\t0\t0\thttps://github.com/o/r/pull/2\t2026-09-02T09:00:00Z\n")
	t.Setenv("SWARM_PRS", "a\t\thttps://github.com/o/r/pull/1\t2026-09-02T12:00:00Z\t\t\n"+
		"b\t\thttps://github.com/o/r/pull/2\t2026-09-02T11:00:00Z\t\t\n")
	got := runFixture(t, handoff("", ""), "", "_dataset", board, filepath.Join(dir, "agents.tsv"), filepath.Join(dir, "events.tsv"),
		filepath.Join(proj, ".swarm", "findings.tsv"), filepath.Join(dir, "projects"), filepath.Join(dir, "archive"), out)
	wantOut := "wrote 3 stories to " + out + " (1 kept from the last run)\n"
	if got.code != 0 || got.stdout != wantOut {
		t.Fatalf("_dataset: code %d, stdout %q, stderr %q; want 0 and %q", got.code, got.stdout, got.stderr, wantOut)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(lines) != 3 || !strings.Contains(lines[0], `"slug": "old"`) {
		t.Fatalf("dataset.jsonl is %q; want the kept line first, then b and a", data)
	}
	for _, c := range []struct{ line, part string }{
		{lines[1], `"slug": "b"`}, {lines[1], `"planner_model": "sonnet"`}, {lines[1], `"trigger": "attempt 2"`},
		{lines[1], `"touches": ["src/b.txt"]`}, {lines[1], `"text": "---\nkind: code\nepic: e2\n`}, {lines[1], `"cost_usd": 0.5`},
		{lines[2], `"slug": "a"`}, {lines[2], `"planner_model": "opus"`}, {lines[2], `"escalations": []`},
		{lines[2], `"touches": ["src/a.txt"]`}, {lines[2], `"cost_usd": 1.25`}, {lines[2], `"pr": "https://github.com/o/r/pull/1"`},
	} {
		if !strings.Contains(c.line, c.part) {
			t.Errorf("dataset.jsonl's line %q has no %s", c.line, c.part)
		}
	}
}
