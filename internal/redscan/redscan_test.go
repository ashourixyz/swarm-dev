package redscan

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// redscanCase is one case of testdata/bash.txt, which bash's ci_red_scan and review_red_scan
// recorded through stubs of the same reads these fakes stand for. Its fields are the stubs' inputs.
type redscanCase struct {
	pre      string            // red-heads.tsv before the scan
	ghDate   string            // what gh api prints for the head's commit time
	ghExit   int               // gh api's exit
	gate     map[string]string // ci_gate head's answer by head, "<rc>:<out>"; a head missing is pending (2)
	pane     *string           // the builder's pane_id; nil is p9
	state    string            // read_state; empty is idle
	ladderRC int               // ladder_step's exit
	// review_red_scan's reads
	noLadder, noStory, baseMerged bool
	paneID, reviewPane, prHead    *string
	envFails                      bool
	slugOut                       *string
	slugFails                     bool
}

// redscanStr points at s, for the fields whose zero is not their default.
func redscanStr(s string) *string { return &s }

// redscanSince is every case's build start.
const redscanSince = "2026-12-16T09:00:00Z"

// redscanTwo is a build with one red head and a second head seen.
const redscanTwo = "s h1 2026-12-16T09:30:00Z seen\ns h1 2026-12-16T10:00:00Z red\ns h2 2026-12-16T10:30:00Z seen\n"

// redscanFiles is the store: the files by path.
type redscanFiles struct {
	iface.Store
	files map[string]string
}

func (s *redscanFiles) ReadFile(p string) ([]byte, error) {
	v, ok := s.files[p]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return []byte(v), nil
}

func (s *redscanFiles) AppendLine(p, line string) error {
	s.files[p] += line + "\n"
	return nil
}

func (s *redscanFiles) IsFile(p string) bool { _, ok := s.files[p]; return ok }

// redscanHost is gh: the commit time and the PR's head, each call logged as the bash stub logs it.
type redscanHost struct {
	c     redscanCase
	calls *[]string
}

func (h redscanHost) Run(_ context.Context, args ...string) iface.GhResult {
	*h.calls = append(*h.calls, "gh "+strings.Join(args, " "))
	if args[0] == "api" {
		out := ""
		if h.c.ghDate != "" {
			out = h.c.ghDate + "\n"
		}
		return iface.GhResult{Stdout: []byte(out), Exit: h.c.ghExit}
	}
	head := "h2"
	if h.c.prHead != nil {
		head = *h.c.prHead
	}
	return iface.GhResult{Stdout: []byte(head + "\n")}
}

// redscanDeps builds the fakes for c, with the call log and stderr they write to.
func redscanDeps(c redscanCase) (Deps, *redscanFiles, *[]string, *bytes.Buffer) {
	calls := &[]string{}
	files := &redscanFiles{files: map[string]string{"/b/stories/s.md": "---\nrepo: x\n---\n"}}
	if c.pre != "" {
		files.files["/p/.swarm/red-heads.tsv"] = c.pre
	}
	if c.noStory {
		delete(files.files, "/b/stories/s.md")
	}
	or := func(p *string, def string) string {
		if p == nil {
			return def
		}
		return *p
	}
	stderr := &bytes.Buffer{}
	d := Deps{
		Host:     redscanHost{c, calls},
		Store:    files,
		Now:      func() time.Time { return time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC) },
		RedHeads: "/p/.swarm/red-heads.tsv",
		Board:    "/b",
		Ladder:   !c.noLadder,
		PaneID:   or(c.paneID, "p1"),
		Stderr:   stderr,
		CIGate: func(_ context.Context, repo, head string) (string, int) {
			*calls = append(*calls, "ci_gate head "+repo+" "+head)
			a, ok := c.gate[head]
			if !ok {
				return "", 2
			}
			var rc int
			_, _ = fmt.Sscanf(a, "%d:", &rc)
			return a[strings.Index(a, ":")+1:], rc
		},
		BuildStarted: func(string) string { return redscanSince },
		BaseMerged: func(slug, sha string) bool {
			*calls = append(*calls, "base_merged "+slug+" "+sha)
			return c.baseMerged
		},
		BuilderPane: func(string) string { return or(c.pane, "p9") },
		ReadState: func(string) string {
			if c.state == "" {
				return "idle"
			}
			return c.state
		},
		ReviewPane: func() string { return or(c.reviewPane, "s") },
		StoryEnv:   func(string) bool { return !c.envFails },
		LadderStep: func(slug, trigger string) int {
			*calls = append(*calls, "ladder_step "+slug+" "+trigger)
			return c.ladderRC
		},
		RepoSlug: func(repo string) (string, bool) {
			*calls = append(*calls, "repo_slug "+repo)
			return or(c.slugOut, "o/r"), !c.slugFails
		},
		Field: func(file, key string) string {
			if file == "/b/stories/s.md" && key == "repo" {
				return "x"
			}
			return ""
		},
	}
	return d, files, calls, stderr
}

// redscanRecord is a run's record in testdata/bash.txt's form.
func redscanRecord(ok bool, files *redscanFiles, calls []string, stderr string) string {
	rc := 1
	if ok {
		rc = 0
	}
	var b strings.Builder
	fmt.Fprintf(&b, "rc=%d\n--- red-heads\n%s--- stderr\n%s--- calls\n", rc, files.files["/p/.swarm/red-heads.tsv"], stderr)
	for _, c := range calls {
		b.WriteString(c + "\n")
	}
	return b.String()
}

// redscanRecorded is testdata/bash.txt's record of each case, by name.
func redscanRecorded(t *testing.T) map[string]string {
	t.Helper()
	data, err := os.ReadFile("testdata/bash.txt")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, part := range strings.Split(string(data), "=== ")[1:] {
		name, body, _ := strings.Cut(part, "\n")
		out[name] = body
	}
	return out
}

// redscanCheck compares a run's record with the bash's for the case name.
func redscanCheck(t *testing.T, recorded map[string]string, name, got string) {
	t.Helper()
	want, ok := recorded[name]
	if !ok {
		t.Fatalf("testdata/bash.txt has no %s", name)
	}
	if got != want {
		t.Errorf("%s: got\n%s\nwant (bash)\n%s", name, got, want)
	}
}

// redscanCases is ci_red_scan's cases, each scanning head for story s in o/r.
var redscanCases = []struct {
	name, head string
	c          redscanCase
}{
	{"seen-commit-time", "h1", redscanCase{ghDate: "2026-12-16T10:00:00Z"}},
	{"seen-failed-read", "h1", redscanCase{ghExit: 1}},
	{"seen-failed-read-with-date", "h1", redscanCase{ghExit: 1, ghDate: "2026-12-16T10:00:00Z"}},
	{"seen-malformed-date", "h1", redscanCase{ghDate: "yesterday"}},
	{"seen-once", "h1", redscanCase{pre: "s h1 2026-12-16T10:00:00Z seen\n"}},
	{"old-head", "h1", redscanCase{ghDate: "2026-12-16T08:00:00Z", gate: map[string]string{"h1": "1:ci (failure)"}}},
	{"judged-green", "h1", redscanCase{ghDate: "2026-12-16T10:00:00Z", gate: map[string]string{"h1": "0:"}}},
	{"judged-red", "h1", redscanCase{ghDate: "2026-12-16T10:00:00Z", gate: map[string]string{"h1": "1:test (failure)"}}},
	{"judged-timed-out", "h1", redscanCase{ghDate: "2026-12-16T10:00:00Z", gate: map[string]string{"h1": "1:test (timed_out)"}}},
	{"judged-cancelled", "h1", redscanCase{ghDate: "2026-12-16T10:00:00Z", gate: map[string]string{"h1": "1:test (cancelled)"}}},
	{"judged-pending", "h1", redscanCase{ghDate: "2026-12-16T10:00:00Z", gate: map[string]string{"h1": "3:error"}}},
	{"judged-final", "h1", redscanCase{pre: "s h1 2026-12-16T09:30:00Z seen\ns h1 2026-12-16T10:00:00Z green\n", gate: map[string]string{"h1": "1:x (failure)"}}},
	{"judged-replaced", "h2", redscanCase{pre: "s h1 2026-12-16T09:30:00Z seen\n", ghDate: "2026-12-16T10:00:00Z", gate: map[string]string{"h1": "1:x (failure)", "h2": "3:"}}},
	{"two-watches-one-head", "h2", redscanCase{pre: "s h1 2026-12-16T09:30:00Z seen\ns h1 2026-12-16T10:00:00Z red\ns h1 2026-12-16T10:00:01Z red\n", ghDate: "2026-12-16T10:30:00Z"}},
	{"red-before-build", "h2", redscanCase{pre: "s h1 2026-12-16T08:30:00Z seen\ns h1 2026-12-16T08:40:00Z red\nt h3 2026-12-16T09:30:00Z red\n", ghDate: "2026-12-16T10:30:00Z", gate: map[string]string{"h2": "1:x (failure)"}}},
	{"reached-idle", "h2", redscanCase{pre: redscanTwo, gate: map[string]string{"h2": "1:x (failure)"}}},
	{"reached-herdr-idle", "h2", redscanCase{pre: redscanTwo, gate: map[string]string{"h2": "1:x (failure)"}, state: "herdr:idle"}},
	{"reached-herdr-done", "h2", redscanCase{pre: redscanTwo, gate: map[string]string{"h2": "1:x (failure)"}, state: "herdr:done"}},
	{"reached-busy", "h2", redscanCase{pre: redscanTwo, gate: map[string]string{"h2": "1:x (failure)"}, state: "working"}},
	{"reached-closed", "h2", redscanCase{pre: redscanTwo, gate: map[string]string{"h2": "1:x (failure)"}, pane: redscanStr("")}},
	{"green-head", "h3", redscanCase{pre: redscanTwo + "s h2 2026-12-16T11:00:00Z red\ns h3 2026-12-16T11:30:00Z seen\n", gate: map[string]string{"h3": "0:"}}},
	{"refused-head", "h2", redscanCase{pre: redscanTwo + "s h2 2026-12-16T11:00:00Z red\ns h2 2026-12-16T11:10:00Z refused\n"}},
	{"ladder-partway", "h2", redscanCase{pre: redscanTwo + "s h2 2026-12-16T11:00:00Z red\n", ladderRC: redscanPartway}},
	{"ladder-busy", "h2", redscanCase{pre: redscanTwo + "s h2 2026-12-16T11:00:00Z red\n", ladderRC: redscanBusy}},
	{"ladder-refused", "h2", redscanCase{pre: redscanTwo + "s h2 2026-12-16T11:00:00Z red\n", ladderRC: 1}},
}

// Each case's red-heads.tsv, stderr, calls and result are bash ci_red_scan's.
func TestScanMatchesBash(t *testing.T) {
	recorded := redscanRecorded(t)
	for _, tc := range redscanCases {
		t.Run(tc.name, func(t *testing.T) {
			d, files, calls, stderr := redscanDeps(tc.c)
			got := Scan(context.Background(), d, "o/r", tc.head, "s")
			redscanCheck(t, recorded, tc.name, redscanRecord(got, files, *calls, stderr.String()))
		})
	}
}

// The ladder's numbers are bin/lib/lifecycle.sh's.
func TestScanLadderNumbers(t *testing.T) {
	if redscanRedHeads != 2 || redscanPartway != 4 || redscanBusy != 5 {
		t.Errorf("red heads %d, partway %d, busy %d; want 2, 4, 5", redscanRedHeads, redscanPartway, redscanBusy)
	}
}
