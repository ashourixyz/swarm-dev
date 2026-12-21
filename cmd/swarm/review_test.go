package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

// reviewTestURL is the PR the tests put a story in review with.
const reviewTestURL = "https://github.com/o/proj/pull/5"

// reviewTestCall is a run of the binary over a project whose board holds story s1, which depends on p1,
// and p1 with status p1Status. Its die file is die, under the project.
func reviewTestCall(t *testing.T, p1Status string) (c *call, out, errs *bytes.Buffer) {
	t.Helper()
	proj := t.TempDir()
	reviewTestWrite(t, proj+"/docs/stories/s1.md", "---\nstatus: ready\nkind: code\ndepends_on: [p1]\n---\n\n# s1\n")
	reviewTestWrite(t, proj+"/docs/stories/p1.md", "---\nstatus: "+p1Status+"\nkind: code\n---\n\n# p1\n")
	reviewTestWrite(t, proj+"/.swarm/die", "")
	out, errs = &bytes.Buffer{}, &bytes.Buffer{}
	c = &call{stdout: out, stderr: errs, store: store.Files{}, frame: frame{
		project: proj, board: proj + "/docs", eventsLog: proj + "/.swarm/events.tsv", dieFile: proj + "/.swarm/die",
		agentNameMax: "32", env: map[string]string{frameEnvStateDir: proj + "/.swarm/state", frameEnvPaneDir: proj + "/.swarm/panes",
			frameEnvRetiredLog: proj + "/.swarm/retired.tsv"},
	}}
	return c, out, errs
}

// reviewTestWrite writes body to path, making its folder.
func reviewTestWrite(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// reviewTestState is s1's board-state value for key.
func reviewTestState(t *testing.T, c *call, key string) string {
	t.Helper()
	r := frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project}
	v, _, err := r.GetFM(c.frame.board+"/stories/s1.md", key)
	if err != nil {
		t.Fatalf("read %s: %v", key, err)
	}
	return strings.TrimSpace(string(v))
}

// close's keep puts a story in review through reviewMarkState, close-arms' `_review-state` arm moved to
// Go: with p1 open, s1 is blocked, held_by p1, its prs: and kept: written, p1 the answer; with p1 done,
// s1 is in review with nothing held. Neither logs an events.tsv line. If the state's write or its
// parents read went unwired, or the open parent were dropped, this goes red.
func TestReviewMarkState(t *testing.T) {
	for _, tc := range []struct {
		name, p1, kept, held, status string
	}{
		{"an open parent holds it blocked", "ready", "k1", "p1", "blocked"},
		{"a done parent puts it in review", "done", "", "", "review"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, out, errs := reviewTestCall(t, tc.p1)
			set := func(file string, pairs []frontmatter.Pair) error { return reviewSet(c, file, pairs) }
			held, err := reviewMarkState(c, set, c.frame.board+"/stories/s1.md", tc.kept, []string{reviewTestURL})
			if err != nil || held != tc.held {
				t.Fatalf("reviewMarkState gave %q, %v; want %q, nil (stderr %q)", held, err, tc.held, errs.String())
			}
			got := strings.Join([]string{reviewTestState(t, c, "status"), reviewTestState(t, c, "held_by"),
				reviewTestState(t, c, "prs"), reviewTestState(t, c, "kept")}, "|")
			if want := tc.status + "|" + tc.held + "|" + reviewTestURL + "|" + tc.kept; got != want {
				t.Errorf("s1's status|held_by|prs|kept is %q; want %q", got, want)
			}
			if _, err := os.Stat(c.frame.eventsLog); !os.IsNotExist(err) || out.Len() != 0 {
				t.Errorf("events.tsv stat %v, stdout %q; want no events.tsv and nothing printed", err, out.String())
			}
		})
	}
}

// The hand-over's waiter waits on this process, the review entry, as close_when_idle's starter is given
// it: if it were given another pid (the parent's, os.Getppid), this goes red.
func TestReviewHandOverWaitsOnThisProcess(t *testing.T) {
	c, _, _ := reviewTestCall(t, "ready")
	var got []string
	start := func(_ *call, name, pane string, pid int) int {
		got = append(got, name, pane, strconv.Itoa(pid))
		return 7
	}
	d, err := reviewHandOverDeps(c, start)
	if err != nil {
		t.Fatal(err)
	}
	if code := d.CloseWhenIdle("review-s1", "w:r"); code != 7 {
		t.Errorf("CloseWhenIdle gave %d; want the starter's 7", code)
	}
	if want := []string{"review-s1", "w:r", strconv.Itoa(os.Getpid())}; strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("the starter was given %q; want %q", got, want)
	}
}

// A review with no slug, or a slug with no story or epic, dies as bash did inside $( ): its line on
// stderr, exit 1, and no die line, so main logs failed (exit 1). If either wrote the die file, this goes red.
func TestReviewNestedDiesLeaveNoDieLine(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"no slug", nil, "swarm: 1: slug\n"},
		{"no item", []string{"zz", reviewTestURL}, "swarm: no story or epic 'zz' in <board>\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _, errs := reviewTestCall(t, "ready")
			c.args = tc.args
			code := reviewCmd(c)
			die, _ := os.ReadFile(c.frame.dieFile)
			want := strings.ReplaceAll(tc.want, "<board>", c.frame.board)
			if code != 1 || errs.String() != want || len(die) != 0 {
				t.Errorf("review %v: exit %d, stderr %q, die file %q; want 1, %q, empty", tc.args, code, errs.String(), die, want)
			}
		})
	}
}
