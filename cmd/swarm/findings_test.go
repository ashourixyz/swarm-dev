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

// findingsTestHost stands in for gh: a call answers holds prints its answer, any other fails as a 404,
// and each is recorded.
type findingsTestHost struct {
	calls   []string
	answers map[string]string
}

func (h *findingsTestHost) Run(_ context.Context, args ...string) iface.GhResult {
	key := strings.Join(args, " ")
	h.calls = append(h.calls, key)
	if out, ok := h.answers[key]; ok {
		return iface.GhResult{Stdout: []byte(out)}
	}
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

// If the entry stops printing what the rules print, such as the line of a new test with no FAIL line in
// the PR's body, this goes red.
func TestFindingsPrints(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "proj/.git"), 0o755); err != nil {
		t.Fatal(err)
	}
	var out, errs bytes.Buffer
	c := &call{args: []string{"proj", "7"}, stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{},
		frame: readFrame([]string{"SWARMDEV_PROJECT=" + filepath.Join(root, "proj"), "SWARMDEV_CFG_repos_dir=" + root})}
	code := findingsRun(c, &findingsTestHost{answers: map[string]string{
		"repo view https://github.com/o/r.git --json nameWithOwner": `{"nameWithOwner":"o/r"}`,
		"api repos/o/r/pulls/7":                `{"head":{"sha":"1111111111111111111111111111111111111111"}}`,
		"pr view 7 --repo o/r --json body,url": `{"url":"https://github.com/o/r/pull/7","body":"none"}`,
		"pr diff 7 --repo o/r":                 "diff --git a/x_test.go b/x_test.go\n--- a/x_test.go\n+++ b/x_test.go\n@@ -1,1 +1,2 @@\n package x\n+func TestX(t *testing.T) {}\n",
	}}, findingsTestRepo{})
	want := "  rules-unchecked: TestX has no FAIL line in the PR body (log-finding --reviewer ci rules-unchecked https://github.com/o/r/pull/7 …)\n"
	if code != 0 || !strings.HasSuffix(out.String(), want) {
		t.Errorf("findings proj 7: code %d, stderr %q, stdout %q; want 0 and %q last", code, errs.String(), out.String(), want)
	}
}
