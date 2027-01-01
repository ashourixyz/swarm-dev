package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The whole reconcile while GitHub's rate limit refuses its batch, against the same board read by the batch.

const (
	// reconcileSingleLog is the start of each arm of the gh stub: it logs the call.
	reconcileSingleLog     = `echo "$1 $2" >> "${0%/*}/calls"; `
	reconcileSingleRefused = reconcileSingleLog + `echo "GraphQL: API rate limit already exceeded for user ID 1." >&2; exit 1 ;;`
	reconcileSingleURL     = "https://github.com/o/r/pull/"
	reconcileSingleNoBatch = `  "api graphql") ` + reconcileSingleRefused + "\n"
	reconcileSingleNoGQL   = reconcileSingleNoBatch + `  "pr "*|"repo "*) ` + reconcileSingleRefused + "\n"
	reconcileSingleNoREST  = `  "api repos/"*) ` + reconcileSingleRefused + "\n"
	// reconcileSingleNoCloser is REST's answer on who closed PR 2: nobody it names, so it was not combined.
	reconcileSingleNoCloser = `  "api repos/o/r/issues/2") echo '{"closed_by":null}' ;;` + "\n"
)

// reconcileSingleEnd is how one run left its board: its exit, its two streams, and each file of the board and
// its state by path, with the worktrees that are still there.
type reconcileSingleEnd struct {
	code          int
	out, err      string
	files, before string
	calls         []string
}

// reconcileSingleRun runs reconcile over a git project with no upstream whose stories are items (a slug: its
// frontmatter), each with its worktree on story/<slug>. gh is the stub's arms, HEAD in it the worktrees' head.
func reconcileSingleRun(t *testing.T, items map[string]string, gh string) reconcileSingleEnd {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cfg, proj := filepath.Join(root, "gitconfig"), filepath.Join(root, "proj")
	pullBoardWrite(t, cfg, "[user]\n\tname = t\n\temail = t@t\n[init]\n\tdefaultBranch = main\n")
	t.Setenv("GIT_CONFIG_GLOBAL", cfg)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv(stateLockWaitVar, "")
	refsGit(t, root, "init", "-q", "proj")
	refsGit(t, proj, "remote", "add", "origin", "https://github.com/o/r.git")
	pullBoardWrite(t, filepath.Join(proj, ".gitignore"), ".swarm/\n")
	for slug, text := range items {
		pullBoardWrite(t, filepath.Join(proj, "docs/stories", slug+".md"), "---\nkind: code\n"+text+"---\n# "+slug+"\n")
	}
	refsGit(t, proj, "add", "-A")
	refsGit(t, proj, "commit", "-q", "-m", "board")
	for slug := range items {
		refsGit(t, proj, "worktree", "add", "-q", "-b", "story/"+slug, proj+"-wt/"+slug)
	}
	head := refsGit(t, proj, "rev-parse", "HEAD")
	f := movedReconcileOver(t, strings.ReplaceAll(gh, "HEAD", head), proj,
		[]string{envProject + "=" + proj, envBoard + "=" + proj + "/docs", envBoardRel + "=docs/", frameEnvBoardPaths + "=docs/stories/"})
	end := reconcileSingleEnd{before: reconcileSingleFiles(t, proj)}
	end.code = reconcileCmd(f.c)
	end.out, end.err = strings.ReplaceAll(f.out.String(), root, "ROOT"), strings.ReplaceAll(f.err.String(), root, "ROOT")
	end.files = reconcileSingleFiles(t, proj)
	if calls := pullBoardRead(t, filepath.Join(f.c.frame.home, "bin", "calls")); calls != "gone" {
		end.calls = strings.Split(strings.TrimSpace(calls), "\n")
	}
	return end
}

// reconcileSingleFiles is each file of proj's board and of its state with its text, and each worktree.
func reconcileSingleFiles(t *testing.T, proj string) string {
	t.Helper()
	var b strings.Builder
	for _, dir := range []string{"/docs/stories", "/.swarm/board-state"} {
		err := filepath.WalkDir(proj+dir, func(path string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				b.WriteString(strings.TrimPrefix(path, proj) + ":\n" + pullBoardRead(t, path))
			}
			return err
		})
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
	trees, err := filepath.Glob(proj + "-wt/*")
	if err != nil {
		t.Fatal(err)
	}
	for _, tree := range trees {
		b.WriteString("worktree " + filepath.Base(tree) + "\n")
	}
	return b.String()
}

// reconcileSingleSame fails the test unless got ended as batch did, with each of want in the batch's stdout.
func reconcileSingleSame(t *testing.T, got, batch reconcileSingleEnd, want ...string) {
	t.Helper()
	for _, line := range want {
		if !strings.Contains(batch.out, line) {
			t.Errorf("the batch's run printed %q; want %q in it", batch.out, line)
		}
	}
	if batch.code != 0 || got.code != 0 || got.out != batch.out || got.err != batch.err {
		t.Errorf("exit %d, stdout %q, stderr %q\nthe batch's: exit %d, stdout %q, stderr %q", got.code, got.out, got.err, batch.code, batch.out, batch.err)
	}
	if got.files != batch.files {
		t.Errorf("the board ended as\n%s\nand with the batch as\n%s", got.files, batch.files)
	}
}

// reconcileSinglePRs is a board with a merged, a closed and an open PR, in review.
func reconcileSinglePRs() map[string]string {
	return map[string]string{"a": "status: review\nprs: " + reconcileSingleURL + "1\n", "b": "status: review\nprs: " + reconcileSingleURL + "2\n",
		"c": "status: review\nprs: " + reconcileSingleURL + "3\n"}
}

// reconcileSingleBranches is a board of ready stories with a worktree and no PR on them: a's branch merged,
// b's merged and then had a PR closed unmerged, and c's has none.
func reconcileSingleBranches() map[string]string {
	return map[string]string{"a": "status: ready\n", "b": "status: ready\n", "c": "status: ready\n"}
}

// If a batch GitHub's rate limit refused ends reconcile, or its PRs then read as anything but what gh pr view
// says, no merged story is finished until the budget resets: this goes red.
func TestReconcileSinglePRs(t *testing.T) {
	batch := reconcileSingleRun(t, reconcileSinglePRs(), reconcileSingleNoCloser+
		`  "api graphql") echo '{"data":{"repository":{"p1":{"state":"MERGED"},"p2":{"state":"CLOSED"},"p3":{"state":"OPEN"}}}}' ;;`)
	single := reconcileSingleRun(t, reconcileSinglePRs(), reconcileSingleNoCloser+reconcileSingleNoBatch+`  "pr view") case "$3" in
    */1) echo '{"state":"MERGED"}' ;; */2) echo '{"state":"CLOSED"}' ;; */3) echo '{"state":"OPEN"}' ;; *) exit 1 ;; esac ;;
  "pr list") echo 0 ;;`)
	reconcileSingleSame(t, single, batch, "merged: a, marked done", "back to ready: b (closed without merging: "+reconcileSingleURL+"2)")
	if strings.Count(strings.Join(single.calls, "\n"), "api graphql") != 1 {
		t.Errorf("gh's refused calls are %q; want the batch once", single.calls)
	}
}

// If, with every GraphQL read refused, reconcile reads no branch by REST, takes the newest closed PR for the
// merged one, or asks GraphQL for the state of the PR it found, a merged story is not finished as it is with
// the batch, or a story whose branch has no PR loses its worktree: this goes red.
func TestReconcileSingleBranches(t *testing.T) {
	const node = `{"url":"` + reconcileSingleURL + `N","headRefOid":"HEAD"}`
	pull := func(n, at string) string {
		return `{"html_url":"` + reconcileSingleURL + n + `","merged_at":` + at + `,"head":{"sha":"HEAD"}}`
	}
	list := func(slug, rows string) string {
		return `  "api repos/o/r/pulls?state=closed&head=o%3Astory%2F` + slug + `&per_page=100") echo '[` + rows + `]' ;;` + "\n"
	}
	const at = `"2026-12-13T14:05:00Z"`
	batch := reconcileSingleRun(t, reconcileSingleBranches(), `  "api graphql") echo '{"data":{"repository":{`+
		`"h_a":{"nodes":[`+strings.Replace(node, "N", "5", 1)+`]},"o_a":{"totalCount":0},`+
		`"h_b":{"nodes":[`+strings.Replace(node, "N", "7", 1)+`]},"o_b":{"totalCount":0},`+
		`"h_c":{"nodes":[]},"o_c":{"totalCount":0}}}}' ;;`)
	single := reconcileSingleRun(t, reconcileSingleBranches(), reconcileSingleNoGQL+
		list("a", pull("5", at))+list("b", pull("8", "null")+","+pull("7", at))+list("c", "")+
		`  "api repos/o/r/pulls?state=open&"*) echo '[]' ;;`)
	reconcileSingleSame(t, single, batch, "found: a's PR "+reconcileSingleURL+"5 merged", "found: b's PR "+reconcileSingleURL+"7 merged",
		"merged: a, marked done", "merged: b, marked done")
	if !strings.HasSuffix(batch.files, "\nworktree c\n") || strings.Contains(batch.files, "worktree a") {
		t.Errorf("the batch's run left\n%s\nwant c's worktree alone", batch.files)
	}
}

// If, with both budgets spent, reconcile asks on past the first single read, takes one for an unread PR or
// changes a story, this goes red: it ends on the rate limit after the batch and one read by each API.
func TestReconcileSingleBothSpent(t *testing.T) {
	const line = "swarm: reconcile: GitHub's rate limit refused a read of the PRs; the budget resets at 2026-12-13T14:05:00Z, so run it again after that\n"
	const reset = `  "api rate_limit") echo "1797170700 2026-12-13T14:05:00Z" ;;`
	for name, tc := range map[string]struct {
		items map[string]string
		calls string
	}{
		"PRs":      {reconcileSinglePRs(), "api graphql\npr view"},
		"branches": {reconcileSingleBranches(), "api graphql\npr list\napi repos/o/r/pulls?state=open&head=o%3Astory%2Fa&per_page=100"},
	} {
		t.Run(name, func(t *testing.T) {
			end := reconcileSingleRun(t, tc.items, reconcileSingleNoGQL+reconcileSingleNoREST+reset)
			if end.code != reconcileDied || end.out != "" || end.err != line {
				t.Errorf("exit %d, stdout %q, stderr %q; want %d, nothing and %q", end.code, end.out, end.err, reconcileDied, line)
			}
			if got := strings.Join(end.calls, "\n"); got != tc.calls {
				t.Errorf("gh was asked\n%s\nwant\n%s", got, tc.calls)
			}
			if end.files != end.before {
				t.Errorf("the board went from\n%s\nto\n%s", end.before, end.files)
			}
		})
	}
}
