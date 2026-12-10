package main

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// unreviewedHost is a gh whose `api repos/<o>/<r> --jq .full_name` gives names[<o>/<r>], or <o>/<r>
// itself when names has none, and fails for a repo in fail.
type unreviewedHost struct {
	names map[string]string
	fail  string
}

func (h unreviewedHost) Run(_ context.Context, args ...string) iface.GhResult {
	if want := []string{"api", args[1], "--jq", ".full_name", "--hostname", "github.com"}; strings.Join(args, " ") != strings.Join(want, " ") {
		return iface.GhResult{Exit: 2, Stderr: []byte("unexpected gh call " + strings.Join(args, " "))}
	}
	repo := strings.TrimPrefix(args[1], "repos/")
	if repo == h.fail {
		return iface.GhResult{Exit: 1}
	}
	if n, ok := h.names[repo]; ok {
		return iface.GhResult{Stdout: []byte(n + "\n")}
	}
	return iface.GhResult{Stdout: []byte(repo + "\n")}
}

// unreviewedRun runs `_unreviewed record` for story s1 of project proj, its worktree's remote origin,
// on PR url, and gives its exit code, stdout and stderr.
func unreviewedRun(proj, origin, url string, host unreviewedHost) (int, string, string) {
	var out, errs strings.Builder
	c := &call{args: []string{unreviewedRecord, "s1", origin, url, "nothing was started"}, stdout: &out, stderr: &errs,
		store: store.Files{}, frame: frame{project: proj, board: filepath.Join(proj, "docs")}}
	return unreviewed(c, host), out.String(), errs.String()
}

// If review-agent's record stops refusing a PR in another repo than the story's worktree, stops
// recording it under the story's epic and the clock's time, stops adding a record on each refusal
// (which a later conductor's report needs), records or refuses a PR of the worktree's own repo, one
// under a renamed or moved repo's new name while origin keeps the old one, or one whose remote is not
// GitHub's, or lets through a fork of the same name or a PR whose repo gh cannot read, a check goes red.
func TestUnreviewedRecordsAnotherReposPR(t *testing.T) {
	proj := filepath.Join(t.TempDir(), "proj")
	story := filepath.Join(proj, "docs", "stories", "s1.md")
	if err := os.MkdirAll(filepath.Dir(story), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(story, []byte("---\nstatus: ready\nepic: e\nrepo: app\n---\n\n# s1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 9, 11, 0, 0, 0, time.UTC)
	t.Setenv("SWARM_DASH_NOW", strconv.FormatInt(now.Unix(), 10))
	record := filepath.Join(proj, ".swarm", "unreviewed", "s1")
	const pr = "https://github.com/o/tmpl/pull/7"
	for _, origin := range []string{"https://github.com/o/app.git", "git@github.com:o/app.git"} {
		code, out, errs := unreviewedRun(proj, origin, pr, unreviewedHost{})
		want := pr + " is in o/tmpl, not in o/app, the repo of s1's worktree; nothing was started: review-agent reviews a PR only " +
			"in its story's worktree, so no review agent reviews this one. .swarm/unreviewed/s1 records it, and the lead's drive " +
			"adds it to the copy it keeps of the conductor's report; review it by hand, and give each repo a story of its own\n"
		if code != unreviewedOther || out != want || errs != "" {
			t.Errorf("a PR in another repo (origin %s): code %d, stdout %q, stderr %q; want %d, %q, nothing", origin, code, out, errs, unreviewedOther, want)
		}
	}
	b, err := os.ReadFile(record)
	line := "2026-12-09T11:00:00Z\te\t" + pr + "\tit is in o/tmpl, and its story's worktree is in o/app\n"
	if want := line + line; err != nil || string(b) != want {
		t.Errorf("the record holds %q (%v); want a line for each of the two refusals, %q", b, err, want)
	}
	for _, tc := range []struct{ name, origin, url string }{
		{"the worktree's own repo", "https://github.com/o/app.git", "https://github.com/o/app/pull/3"},
		{"a local remote", "/tmp/app.git", "https://github.com/o/other/pull/3"},
		{"no remote", "", "https://github.com/o/other/pull/3"},
		{"a renamed repo whose origin keeps its old name", "https://github.com/o/old.git", "https://github.com/o/new/pull/3"},
		{"a moved repo whose origin keeps its old owner", "https://github.com/old/new.git", "https://github.com/o/new/pull/3"},
	} {
		if code, out, errs := unreviewedRun(proj, tc.origin, tc.url, unreviewedHost{names: map[string]string{"o/old": "o/new", "old/new": "o/new"}}); code != 0 || out != "" || errs != "" {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want 0 and nothing", tc.name, code, out, errs)
		}
	}
	if b2, err := os.ReadFile(record); err != nil || string(b2) != string(b) {
		t.Errorf("after PRs it does not refuse, the record holds %q (%v); want it as it was", b2, err)
	}
	code, out, errs := unreviewedRun(proj, "https://github.com/o/app.git", pr, unreviewedHost{fail: "o/tmpl"})
	if code != unreviewedFailed || out != "" || errs != "swarm: _unreviewed: gh api repos/o/tmpl failed (exit 1)\n" {
		t.Errorf("gh cannot read the PR's repo: code %d, stdout %q, stderr %q; want %d, nothing, the failed read", code, out, errs, unreviewedFailed)
	}
	if b2, err := os.ReadFile(record); err != nil || string(b2) != string(b) {
		t.Errorf("after a failed gh read, the record holds %q (%v); want it as it was", b2, err)
	}
	fork := "https://github.com/user/app/pull/2"
	if code, out, _ := unreviewedRun(proj, "https://github.com/o/app.git", fork, unreviewedHost{}); code != unreviewedOther ||
		!strings.HasPrefix(out, fork+" is in user/app, not in o/app, the repo of s1's worktree; ") {
		t.Errorf("a fork of the same name: code %d, stdout %q; want %d and its refusal", code, out, unreviewedOther)
	}
}
