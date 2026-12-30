package outcomesjoin

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/ghcache"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// recurringBlockGit runs git in dir as a test user, with no config of the machine's and both commit
// dates 2026-11-10, ten days before joinNow.
func recurringBlockGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_DATE=2026-11-10T12:00:00Z", "GIT_COMMITTER_DATE=2026-11-10T12:00:00Z")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %q: %v\n%s", args, err, out)
	}
}

// The join looks for a kind's check story with its own git, on its own board: over a real repo whose
// origin/HEAD deleted the check story of missing-check on 2026-11-10, the block after the header names
// it, with the kind's PRs in the 30 days before that day and in the 11 days since. vacuous-test, whose
// check story only the local branch deleted, has none. If CheckStory is given another board or another
// git, missing-check's row loses its check and this goes red.
func TestRecurringBlockNamesTheMergedCheckStory(t *testing.T) {
	zoneForTests(t)
	t.Setenv(nowVar, joinNow)
	t.Setenv(reviewersVar, joinReviewers)
	root := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", root)
	repo := filepath.Join(root, "repo")
	write := func(path, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p := Paths{Findings: root + "/findings.tsv", Board: repo + "/docs", Events: root + "/events.tsv"}
	stories := p.Board + "/stories/"
	write(stories+"README.md", "# Stories\n") // the board outlives its stories
	write(stories+"a-check.md", "---\nkind: code\nchecks: missing-check\n---\n")
	write(stories+"b-check.md", "---\nkind: code\nchecks: vacuous-test\n---\n")
	write(p.Findings, joinLines(
		"2026-11-05\tmissing-check\to/r#1\ta\tfixed\tcodex", "2026-11-06\tmissing-check\to/r#2\tb\tfixed\tcodex",
		"2026-11-12\tmissing-check\to/r#3\tc\tfixed\tcodex", "2026-11-05\tvacuous-test\to/r#4\td\tfixed\tcodex",
		"2026-11-06\tvacuous-test\to/r#5\te\tfixed\tcodex", "2026-11-07\tvacuous-test\to/r#6\tf\tfixed\tcodex"))
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"}, {"add", "-A"}, {"commit", "-q", "-m", "board"},
		{"rm", "-q", "docs/stories/a-check.md"}, {"commit", "-q", "-m", "the check merged"},
		{"update-ref", "refs/remotes/origin/main", "HEAD"}, {"symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main"},
		{"rm", "-q", "docs/stories/b-check.md"}, {"commit", "-q", "-m", "not on origin"},
	} {
		recurringBlockGit(t, repo, args...)
	}
	files := store.Files{}
	var out, errOut bytes.Buffer
	j := Join{Store: files, Repo: git.Repo{},
		Rework:  Rework{Cache: ghcache.Cache{Store: files}, Findings: report.Findings{Store: files}},
		Backlog: "conduct-backlog-p", Stdout: &out, Stderr: &errOut}
	if err := j.Run(p); err != nil {
		t.Fatalf("Run: %v", err)
	}
	want := joinLines(joinHeader, "", "recurring\tprs_30d\tcheck\tcheck_merged\tbefore_30d\tsince_30d",
		"missing-check\t3\ta-check\t2026-11-10\t2\t1/11d", "vacuous-test\t3\t\t\t\t")
	if got := out.String(); got != want || errOut.Len() != 0 {
		t.Errorf("stdout after the header:\n%s\nwant:\n%s\nstderr %q, want none",
			strings.TrimPrefix(got, joinHeader), strings.TrimPrefix(want, joinHeader), errOut.String())
	}
}
