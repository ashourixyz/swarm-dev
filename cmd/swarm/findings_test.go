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

// findingsTestHost stands in for gh: every call fails as a 404, and each is recorded.
type findingsTestHost struct{ calls []string }

func (h *findingsTestHost) Run(_ context.Context, args ...string) iface.GhResult {
	h.calls = append(h.calls, strings.Join(args, " "))
	return iface.GhResult{Exit: 1, Stderr: []byte("gh: Not Found (HTTP 404)\n")}
}

// findingsTestRepo stands in for git: it prints the origin https://github.com/o/r.git.
type findingsTestRepo struct{}

func (findingsTestRepo) Run(iface.GitCall) (iface.GitResult, error) {
	return iface.GitResult{Stdout: "https://github.com/o/r.git\n"}, nil
}
func (findingsTestRepo) RunSigner(iface.SignerCall) (iface.SignerResult, error) {
	panic("findings ran a signer program")
}
func (findingsTestRepo) LookPath(string) (string, error) { panic("findings read PATH") }
func (findingsTestRepo) Probe(iface.Probe, time.Duration) (bool, error) {
	panic("findings ran a probe")
}

// findingsTestCall runs the entry with args over a project proj, with repos_dir its parent folder,
// which also holds a repo other, and gives its exit, its stderr and the gh calls it made.
func findingsTestCall(t *testing.T, args ...string) (int, string, []string) {
	t.Helper()
	root := t.TempDir()
	for _, d := range []string{"proj/.git", "other/.git"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	var out, errs bytes.Buffer
	c := &call{args: args, stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{},
		frame: readFrame([]string{"SWARMDEV_PROJECT=" + filepath.Join(root, "proj"), "SWARMDEV_CFG_repos_dir=" + root})}
	h := &findingsTestHost{}
	code := findingsRun(c, h, findingsTestRepo{})
	return code, strings.ReplaceAll(errs.String(), root, "<root>"), h.calls
}

// If a missing or empty <repo> or <pr> stops dying with the usage line and exit 1, or still calls
// gh, this goes red.
func TestFindingsUsage(t *testing.T) {
	for _, args := range [][]string{nil, {"proj"}, {"", "7"}, {"proj", ""}} {
		code, stderr, calls := findingsTestCall(t, args...)
		if code != 1 || stderr != "swarm: "+findingsUsage+"\n" || len(calls) != 0 {
			t.Errorf("findings %q: code %d, stderr %q, gh calls %q; want 1, the usage line, none", args, code, stderr, calls)
		}
	}
}

// If the entry stops finding the repo under the frame's repos_dir, or stops dying with the rules'
// line after gh's own, this goes red.
func TestFindingsReadsTheFrame(t *testing.T) {
	code, stderr, calls := findingsTestCall(t, "other", "7")
	want := "gh: Not Found (HTTP 404)\nswarm: no GitHub origin for <root>/other\n"
	if code != 1 || stderr != want || len(calls) != 1 || calls[0] != "repo view https://github.com/o/r.git --json nameWithOwner" {
		t.Errorf("findings other 7: code %d, stderr %q, gh calls %q; want 1, %q, the repo view", code, stderr, calls, want)
	}
}
