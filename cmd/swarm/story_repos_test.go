package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// storyReposRun runs _story-repos in a project named proj with args and gives its exit code, stdout
// and stderr.
func storyReposRun(t *testing.T, proj string, args ...string) (int, string, string) {
	t.Helper()
	var out, errs strings.Builder
	c := &call{args: args, stdout: &out, stderr: &errs, store: store.Files{},
		frame: frame{project: proj, board: filepath.Join(proj, "docs"), settings: []setting{{key: reposDirKey, value: filepath.Dir(proj)}}}}
	return storyRepos(c), out.String(), errs.String()
}

// If board-pr open's check stops refusing a story whose touches name a second repo (the template
// repo beside its app), stops naming both repos, refuses a story whose touches stay in its own repo,
// or reads past a file it cannot read, a check goes red.
func TestStoryReposRefusesTwoRepos(t *testing.T) {
	dir := t.TempDir()
	proj := filepath.Join(dir, "proj")
	write := func(name, text string) string {
		p := filepath.Join(dir, "plan", name+".md")
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	both := write("both", "---\nstatus: ready\nrepo: app\ntouches: [main.go, template: base.tf]\n---\n\n# both\n")
	one := write("one", "---\nstatus: ready\nrepo: app\ntouches: [main.go, app: go.mod]\n---\n\n# one\n")
	own := write("own", "---\nstatus: ready\ntouches: [bin/x.sh, proj: docs/x.md]\n---\n\n# own\n")
	code, out, errs := storyReposRun(t, proj, one, both, own)
	want := "both names app and template in its repo: and touches, but a story builds in one repo and its review agent " +
		"reviews only that repo's PR; split it into one story per repo, each with its own repo: line\n"
	if code != storyReposSpan || out != want || errs != "" {
		t.Errorf("a plan with a story in two repos: code %d, stdout %q, stderr %q; want %d, %q, nothing", code, out, errs, storyReposSpan, want)
	}
	if code, out, errs = storyReposRun(t, proj, one, own); code != 0 || out != "" || errs != "" {
		t.Errorf("a plan whose stories each name one repo: code %d, stdout %q, stderr %q; want 0 and nothing", code, out, errs)
	}
	missing := filepath.Join(dir, "plan", "gone.md")
	if code, out, errs = storyReposRun(t, proj, missing, both); code != storyReposFailed || out != "" || !strings.HasPrefix(errs, "swarm: _story-repos: cannot read "+missing) {
		t.Errorf("a story file that is gone: code %d, stdout %q, stderr %q; want %d, nothing, the read's failure", code, out, errs, storyReposFailed)
	}
	if code, _, errs = storyReposRun(t, proj); code != exitUsage || errs != "swarm: _story-repos takes <story file>..., and was given none\n" {
		t.Errorf("no arguments: code %d, stderr %q; want %d and the usage line", code, errs, exitUsage)
	}
}
