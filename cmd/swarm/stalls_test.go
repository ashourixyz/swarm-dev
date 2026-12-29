package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// stallsHost is a gh that answers pr list with one open story PR and counts its calls.
type stallsHost struct{ calls []string }

func (h *stallsHost) Run(_ context.Context, args ...string) iface.GhResult {
	h.calls = append(h.calls, strings.Join(args, " "))
	return iface.GhResult{Stdout: []byte(`[{"url":"https://github.com/o/r/pull/7","headRefName":"story/s","headRefOid":"abc"}]`)}
}

// stallsRepo is a git whose origin is github.com/o/r and that has no story branch.
type stallsRepo struct{}

func (stallsRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	if call.Args[0] == "remote" {
		return iface.GitResult{Stdout: "https://github.com/o/r.git\n"}, nil
	}
	return iface.GitResult{}, nil
}

func (stallsRepo) RunSigner(iface.SignerCall) (iface.SignerResult, error) { panic(doubleRanSigner) }
func (stallsRepo) LookPath(string) (string, error)                        { panic(doubleRanSigner) }
func (stallsRepo) Probe(iface.Probe, time.Duration) (bool, error)         { panic(doubleRanSigner) }

// stallsRunner is a herdr that must not be read. The methods it does not write out panic through the
// nil AgentRunner it embeds, which fails the test as a read would.
type stallsRunner struct {
	iface.AgentRunner
	t *testing.T
}

func (r stallsRunner) Version(time.Duration) (string, error) { return "", nil }
func (r stallsRunner) Agents(time.Duration) ([]byte, error) {
	r.t.Error("herdr was read with no conductor running")
	return nil, nil
}

// stallsProject is a project with story s ready, its build started and its findings file a pass on
// abc, both written long ago, and .swarm/gh-rate holding rate.
func stallsProject(t *testing.T, rate string) frame {
	p := filepath.Join(t.TempDir(), "proj") // its worktree folder, proj-wt, stays in the temp dir
	files := map[string]string{
		"docs/stories/s.md":   "---\nstatus: ready\nkind: code\n---\n\n# s\n",
		".swarm/reviews/s.md": "head: abc\n\n## Findings\n\nnone\n",
		".swarm/gh-rate":      rate,
		".swarm/events.tsv":   "",
	}
	for name, text := range files {
		path := filepath.Join(p, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		past := time.Now().Add(-2 * time.Hour)
		if err := os.Chtimes(path, past, past); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(filepath.Dir(p), filepath.Base(p)+"-wt", "s"), 0o755); err != nil {
		t.Fatal(err)
	}
	return frame{project: p, board: filepath.Join(p, "docs"), settings: []setting{{key: "queue_minutes", value: "30"}}}
}

// If stalls stops reading the open PRs for a story with a passed review, or reads them while the
// saved REST budget is spent, so its reads leave the API budget's back-off, this goes red.
func TestStallsReadsPRsWithinTheBudget(t *testing.T) {
	for name, tc := range map[string]struct {
		rate      string
		calls     int
		out, warn string
	}{
		"budget left": {"4000 5000 9999999999\n", 1,
			"unmerged: s https://github.com/o/r/pull/7, for 2h00m, exit: swarm.sh review s --head abc https://github.com/o/r/pull/7\n", ""},
		"budget spent": {"10 5000 9999999999\n", 0, "", "10 of 5000 REST calls left"},
	} {
		host := &stallsHost{}
		var out, errs bytes.Buffer
		c := &call{stdout: &out, stderr: &errs, frame: stallsProject(t, tc.rate), store: store.Files{}}
		if code := stallsCmd(c, host, stallsRepo{}, stallsRunner{t: t}); code != 0 {
			t.Fatalf("%s: exit %d, stderr %q", name, code, errs.String())
		}
		if len(host.calls) != tc.calls || out.String() != tc.out || !strings.Contains(errs.String(), tc.warn) {
			t.Errorf("%s: gh calls %q, stdout %q, stderr %q", name, host.calls, out.String(), errs.String())
		}
	}
}

// If stalls starts taking an argument, so a typo reads as an option it never has, this goes red.
func TestStallsArguments(t *testing.T) {
	got := runFixture(t, handoff(), "", "stalls", "--all")
	if got.code != exitUsage || got.stdout != "" || len(got.writes) != 0 {
		t.Errorf("stalls --all: code %d, stdout %q, writes %v; want %d and nothing", got.code, got.stdout, got.writes, exitUsage)
	}
}

// slowRepo is a git whose reads in a folder named slow run past their bound.
type slowRepo struct{}

func (slowRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	return iface.GitResult{TimedOut: filepath.Base(call.Dir) == "slow"}, nil
}

func (slowRepo) RunSigner(iface.SignerCall) (iface.SignerResult, error) { panic(doubleRanSigner) }
func (slowRepo) LookPath(string) (string, error)                        { panic(doubleRanSigner) }
func (slowRepo) Probe(iface.Probe, time.Duration) (bool, error)         { panic(doubleRanSigner) }

// If a git read that runs past its bound in one checkout stops stalls reading the others, as next's
// shared 5-second wait does, a ready story in a healthy repo loses its line and this goes red.
func TestStallsSlowCheckoutHidesOnlyItsOwn(t *testing.T) {
	f := stallsProject(t, "")
	f.settings = append(f.settings, setting{key: reposDirKey, value: filepath.Join(f.project, "repos")})
	past := time.Now().Add(-2 * time.Hour)
	for _, name := range []string{"slow", "fast"} {
		path := filepath.Join(f.board, "stories", name+".md")
		if err := os.WriteFile(path, []byte("---\nstatus: ready\nkind: code\nrepo: "+name+"\n---\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, past, past); err != nil {
			t.Fatal(err)
		}
	}
	var out, errs bytes.Buffer
	c := &call{stdout: &out, stderr: &errs, frame: f, store: store.Files{}}
	if code := stallsCmd(c, &stallsHost{}, slowRepo{}, stallsRunner{t: t}); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errs.String())
	}
	if !strings.Contains(out.String(), "idle: fast is ready with no build") || strings.Contains(out.String(), "idle: slow ") ||
		!strings.Contains(errs.String(), "story branches of "+filepath.Join(f.project, "repos", "slow")) {
		t.Errorf("stdout %q, stderr %q: want fast's line, no slow line, and a warning naming slow", out.String(), errs.String())
	}
}

// If stalls stops reading the conductors' inboxes, or reads a read in progress (<name>.reading.md)
// as unread, or ages a note by the file's mtime, which each later note moves, this goes red.
func TestStallsUnreadNote(t *testing.T) {
	f := stallsProject(t, "")
	past := time.Now().Add(-2 * time.Hour)
	stamp := past.UTC().Format("2006-01-02T15:04:05Z")
	files := map[string]string{
		"docs/epics/e.md":   "---\nstatus: active\n---\n",
		"docs/epics/f.md":   "---\nstatus: active\n---\n",
		".swarm/events.tsv": stamp + "\tconduct\te\tlead\tok\n" + stamp + "\tconduct\tf\tlead\tok\n",
		// A later note moved the mtime to now; its first header is two hours old.
		".swarm/inbox/conduct-e.md": "From the lead (" + stamp + "):\n\nstart r\n\nFrom the lead (" +
			time.Now().UTC().Format("2006-01-02T15:04:05Z") + "):\n\nstart r, please\n\n",
		".swarm/inbox/conduct-f.reading.md": "From the lead (" + stamp + "):\n\nread already\n\n",
	}
	for name, text := range files {
		path := filepath.Join(f.project, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var out, errs bytes.Buffer
	c := &call{stdout: &out, stderr: &errs, frame: f, store: store.Files{}}
	if code := stallsCmd(c, &stallsHost{}, stallsRepo{}, stallsRunner{t: t}); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errs.String())
	}
	want := "unread-note: conduct-e (note 2h00m old, not read), exit: swarm.sh close conduct-e, then swarm.sh conduct e\n"
	if !strings.Contains(out.String(), want) || strings.Contains(out.String(), "conduct-f") {
		t.Errorf("stdout %q, stderr %q: want %q and no conduct-f line", out.String(), errs.String(), want)
	}
}

// If stalls stops reading the lead's holds from events.tsv, a held ready story gets its idle line, and
// if it misses the release, a released one gets none: either way this goes red.
func TestStallsLeadHold(t *testing.T) {
	f := stallsProject(t, "")
	path := filepath.Join(f.board, "stories", "r.md")
	nextTestWrite(t, path, "---\nstatus: ready\nkind: code\n---\n")
	past := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(path, past, past); err != nil {
		t.Fatal(err)
	}
	held := "2026-12-14T09:00:00Z\thold\tr\tlead\tlead (the user's call)\n"
	for _, tc := range []struct {
		name, events string
		want         bool
	}{{"held", held, false}, {"released", held + "2026-12-14T10:00:00Z\thold\tr\tlead\treleased\n", true}} {
		nextTestWrite(t, filepath.Join(f.project, ".swarm", "events.tsv"), tc.events)
		var out, errs bytes.Buffer
		c := &call{stdout: &out, stderr: &errs, frame: f, store: store.Files{}}
		if code := stallsCmd(c, &stallsHost{}, stallsRepo{}, stallsRunner{t: t}); code != 0 {
			t.Fatalf("%s: exit %d, stderr %q", tc.name, code, errs.String())
		}
		if got := strings.Contains(out.String(), "idle: r is ready with no build"); got != tc.want {
			t.Errorf("%s: stdout %q; want r's idle line: %v", tc.name, out.String(), tc.want)
		}
	}
}
