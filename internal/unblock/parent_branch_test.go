package unblock

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The fixture's PRs: one on story/p, and the newer one on story/p-v2 that its prs: line names.
const (
	parentBranchTestOrigin = "https://github.com/o/svc"
	parentBranchTestOld    = parentBranchTestOrigin + "/pull/1"
	parentBranchTestNew    = parentBranchTestOrigin + "/pull/2"
	parentBranchTestEarly  = "2026-12-01T10:00:00Z"
	parentBranchTestLate   = "2026-12-02T10:00:00Z"
	parentBranchTestMoved  = "https://github.com/old-owner/svc/pull/1" // parentBranchTestOld before a repo move
)

// parentBranchTestRepo answers git remote get-url origin with the fixture's origin.
type parentBranchTestRepo struct{ iface.Repo }

func (parentBranchTestRepo) Run(iface.GitCall) (iface.GitResult, error) {
	return iface.GitResult{Stdout: parentBranchTestOrigin + "\n"}, nil
}

// parentBranchTestHost is gh: pr list prints list, and pr view <url> prints views[url], or fails
// for a URL it has none for. It logs each call's first three words.
type parentBranchTestHost struct {
	list  string
	views map[string]string
	calls []string
}

func (h *parentBranchTestHost) Run(_ context.Context, args ...string) iface.GhResult {
	h.calls = append(h.calls, strings.Join(args[:3], " "))
	if args[1] == "list" {
		return iface.GhResult{Stdout: []byte(h.list)}
	}
	v, ok := h.views[args[2]]
	if !ok {
		return iface.GhResult{Exit: 1, Stderr: []byte("gh: Could not resolve to a PullRequest")}
	}
	return iface.GhResult{Stdout: []byte(v)}
}

// parentBranchTestView is pr view's JSON for one PR, whose URL gh gives as url.
func parentBranchTestView(url, state, head, created string) string {
	return `{"url":"` + url + `","state":"` + state + `","headRefName":"` + head + `","createdAt":"` + created + `"}`
}

// parentBranchTestBoard is a Board whose story p has prs: (none when it is empty), over host.
func parentBranchTestBoard(t *testing.T, prs string, host *parentBranchTestHost) Board {
	t.Helper()
	proj := t.TempDir()
	if err := os.MkdirAll(proj+"/docs/stories", 0o755); err != nil {
		t.Fatal(err)
	}
	fm := "---\nstatus: review\n"
	if prs != "" {
		fm += "prs: " + prs + "\n"
	}
	if err := os.WriteFile(proj+"/docs/stories/p.md", []byte(fm+"---\n# p\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return Board{
		Reader: frontmatter.Reader{Store: store.Files{}, Board: proj + "/docs", ProjectDir: proj},
		Repo:   parentBranchTestRepo{},
		Host:   host,
		Wait:   time.Minute,
	}
}

// TestParentBranch: the PR and branch a stacked story starts on for parent p. One open PR on story/p
// is the answer with no PR read; with a newer open PR on story/p-v2 in p's prs: line, the newer wins;
// a closed PR in prs: does not count; an old-owner URL of the same PR counts once; a tab splits prs:
// URLs; two opened in the same second, or a PR whose read fails, is an error naming both; with none
// open it fails as open_pr does. If ParentBranch goes back to story/<p>
// for every parent, takes the oldest PR, or picks one of two it cannot tell apart, this goes red.
func TestParentBranch(t *testing.T) {
	cases := []struct {
		name, list, prs string
		views           map[string]string
		want            Parent
		wantErr         []string // each part the error names; nil for no error
		noOpen          bool     // the error is ErrNoOpenPR
		calls           int      // gh calls
	}{
		{name: "one open PR", list: parentBranchTestOld + "\n", prs: parentBranchTestOld,
			want: Parent{parentBranchTestOld, "story/p"}, calls: 1},
		{name: "the newer of two wins", list: parentBranchTestOld + "\n", prs: parentBranchTestOld + " " + parentBranchTestNew,
			views: map[string]string{
				parentBranchTestOld: parentBranchTestView(parentBranchTestOld, "OPEN", "story/p", parentBranchTestEarly),
				parentBranchTestNew: parentBranchTestView(parentBranchTestNew, "OPEN", "story/p-v2", parentBranchTestLate),
			},
			want: Parent{parentBranchTestNew, "story/p-v2"}, calls: 3},
		{name: "the newer wins when only prs: names it", list: "", prs: "[" + parentBranchTestNew + "]",
			views: map[string]string{parentBranchTestNew: parentBranchTestView(parentBranchTestNew, "OPEN", "story/p-v2", parentBranchTestLate)},
			want:  Parent{parentBranchTestNew, "story/p-v2"}, calls: 2},
		{name: "a closed PR in prs: does not count", list: parentBranchTestOld + "\n", prs: parentBranchTestNew,
			views: map[string]string{
				parentBranchTestOld: parentBranchTestView(parentBranchTestOld, "OPEN", "story/p", parentBranchTestEarly),
				parentBranchTestNew: parentBranchTestView(parentBranchTestNew, "CLOSED", "story/p-v2", parentBranchTestLate),
			},
			want: Parent{parentBranchTestOld, "story/p"}, calls: 3},
		{name: "two opened at the same time", list: parentBranchTestOld + "\n", prs: parentBranchTestNew,
			views: map[string]string{
				parentBranchTestOld: parentBranchTestView(parentBranchTestOld, "OPEN", "story/p", parentBranchTestLate),
				parentBranchTestNew: parentBranchTestView(parentBranchTestNew, "OPEN", "story/p-v2", parentBranchTestLate),
			},
			wantErr: []string{"same second", parentBranchTestOld + " (story/p)", parentBranchTestNew + " (story/p-v2)"}, calls: 3},
		{name: "a read that fails", list: parentBranchTestOld + "\n", prs: parentBranchTestNew,
			views:   map[string]string{parentBranchTestOld: parentBranchTestView(parentBranchTestOld, "OPEN", "story/p", parentBranchTestEarly)},
			wantErr: []string{"cannot read " + parentBranchTestNew, "Could not resolve", parentBranchTestOld + ", " + parentBranchTestNew}, calls: 3},
		{name: "a URL from before a repo move is the same PR", list: parentBranchTestOld + "\n", prs: parentBranchTestMoved,
			views: map[string]string{
				parentBranchTestOld:   parentBranchTestView(parentBranchTestOld, "OPEN", "story/p", parentBranchTestEarly),
				parentBranchTestMoved: parentBranchTestView(parentBranchTestOld, "OPEN", "story/p", parentBranchTestEarly),
			},
			want: Parent{parentBranchTestOld, "story/p"}, calls: 3},
		{name: "a tab between prs: URLs", list: parentBranchTestOld + "\n", prs: parentBranchTestOld + "\t" + parentBranchTestNew,
			views: map[string]string{
				parentBranchTestOld: parentBranchTestView(parentBranchTestOld, "OPEN", "story/p", parentBranchTestEarly),
				parentBranchTestNew: parentBranchTestView(parentBranchTestNew, "OPEN", "story/p-v2", parentBranchTestLate),
			},
			want: Parent{parentBranchTestNew, "story/p-v2"}, calls: 3},
		{name: "none open", list: "", noOpen: true, calls: 1},
		{name: "none open of those prs: names", list: "", prs: parentBranchTestNew,
			views:  map[string]string{parentBranchTestNew: parentBranchTestView(parentBranchTestNew, "MERGED", "story/p-v2", parentBranchTestLate)},
			noOpen: true, calls: 2},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			host := &parentBranchTestHost{list: c.list, views: c.views}
			got, err := parentBranchTestBoard(t, c.prs, host).ParentBranch("/repo", "p")
			switch {
			case c.noOpen:
				if !errors.Is(err, ErrNoOpenPR) {
					t.Errorf("err = %v, want ErrNoOpenPR", err)
				}
			case c.wantErr != nil:
				if err == nil || errors.Is(err, ErrNoOpenPR) {
					t.Fatalf("got %+v, %v; want an error naming %q", got, err, c.wantErr)
				}
				for _, part := range c.wantErr {
					if !strings.Contains(err.Error(), part) {
						t.Errorf("error %q does not name %q", err, part)
					}
				}
			default:
				if err != nil || got != c.want {
					t.Errorf("got %+v, %v; want %+v", got, err, c.want)
				}
			}
			if len(host.calls) != c.calls {
				t.Errorf("gh ran %d times (%q), want %d", len(host.calls), host.calls, c.calls)
			}
		})
	}
}
