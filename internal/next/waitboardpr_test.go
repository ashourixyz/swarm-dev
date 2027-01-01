package next

import (
	"os"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// waitBoardPRTestRepo answers each git read by its first word; one with no answer exits 128.
type waitBoardPRTestRepo struct {
	iface.Repo
	answers map[string]string
}

func (r waitBoardPRTestRepo) Run(c iface.GitCall) (iface.GitResult, error) {
	out, ok := r.answers[c.Args[0]]
	if !ok {
		return iface.GitResult{Code: 128}, nil
	}
	return iface.GitResult{Stdout: out}, nil
}

// A read that fails says so in the section, and hides no PR. cmd/swarm's TestStatusWaitsBoardPR* hold the
// rows over a real repo. If a git list that failed gave no row, an origin that is no GitHub repo dropped the
// branch, a failed log dropped a held PR, or a project in no git repo got a row, this goes red.
func TestWaitBoardPRReads(t *testing.T) {
	const branch = "board/scope-e&f"
	refs := "refs/heads/" + branch + "\tc1\t/wt\nrefs/remotes/origin/" + branch + "\tc1\t\n"
	const hub = "https://github.com/x/p"
	hold := "2026-12-30T13:02:41Z\tmerge\t" + hub + "/pull/33\tw1:p1\theld: the user merges it ~~ version=0.51.2\n"
	for _, c := range []struct {
		name    string
		answers map[string]string
		human   bool
		noGit   bool
		want    string
		err     string
	}{
		{"git lists no branch", nil, true, false, "  board PRs: not checked: git for-each-ref exited 128", "git for-each-ref exited 128"},
		{"in no git repo", nil, true, true, "", ""},
		{"origin is no GitHub repo", map[string]string{"for-each-ref": refs, "remote": ""}, true, false,
			"  board PR open: " + branch + ", no link, as origin names no GitHub repo", ""},
		{"a name the link quotes", map[string]string{"for-each-ref": refs, "remote": hub + "\n"}, true, false,
			"  board PR open: " + branch + ", " + hub + "/pulls?q=is:open+head:board/scope-e%26f", ""},
		{"git log fails", map[string]string{"for-each-ref": refs, "remote": hub + "\n"}, false, false,
			"  board PR open: " + hub + "/pull/33", "git log exited 128"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			if !c.noGit {
				if err := os.MkdirAll(root+"/.git", 0o755); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.MkdirAll(root+"/.swarm", 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(root+"/.swarm/events.tsv", []byte(hold), 0o600); err != nil {
				t.Fatal(err)
			}
			rows, err := WaitBoardPRs{Repo: waitBoardPRTestRepo{answers: c.answers}, Store: store.Files{}, Project: root,
				Human: c.human, Granted: func(WaitBoardPRRef) bool { return false }}.Rows()
			said := ""
			if err != nil {
				said = err.Error()
			}
			if got := strings.Join(rows, "\n"); got != c.want || said != c.err {
				t.Errorf("Rows() =\n%s\n%q; want\n%s\n%q", got, said, c.want, c.err)
			}
		})
	}
}
