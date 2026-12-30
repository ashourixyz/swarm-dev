package tidy

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

const (
	originTestTip   = "abcdef0123"
	originTestOther = "9999999999"
	originTestEnded = `[{"state":"MERGED","headRefOid":"` + originTestTip + `"}]`
)

// If an open PR off the tip stopped counting, a PR off the tip counted as the branch's own, or a second
// state on the tip were dropped, a row goes red.
func TestOriginStates(t *testing.T) {
	for _, tc := range []struct {
		name string
		prs  []OriginPR
		want string
	}{
		{"no PR", nil, ""},
		{"an open PR on the tip", []OriginPR{{"OPEN", originTestTip}}, "OPEN"},
		{"an open PR off the tip, after a merged one on it", []OriginPR{{"MERGED", originTestTip}, {"OPEN", originTestOther}}, "OPEN"},
		{"two on the tip", []OriginPR{{"CLOSED", originTestTip}, {"MERGED", originTestTip}}, "CLOSED MERGED"},
		{"one on the tip, one off it", []OriginPR{{"CLOSED", originTestOther}, {"MERGED", originTestTip}}, "MERGED"},
		{"none on the tip", []OriginPR{{"MERGED", originTestOther}}, ""},
	} {
		if got := OriginStates(tc.prs, originTestTip); got != tc.want {
			t.Errorf("%s: OriginStates = %q; want %q", tc.name, got, tc.want)
		}
	}
}

// originTestRepo is a Repo double whose origin has one branch at originTestTip, or answers ls-remote with
// heads when that is set. push is how its push ends, or with only set the push of that branch alone, and
// pushed holds each push's arguments. fetch and pushes are origin's URLs, https://github.com/o/r
// when empty. The embedded nil Repo panics on any other method.
type originTestRepo struct {
	iface.Repo
	branch        string
	fetch, pushes string
	heads         *iface.GitResult
	push          iface.GitResult
	only          string
	pushed        []string
	listed        int // the ls-remote runs
}

func (r *originTestRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	switch {
	case call.Bound <= 0:
		return iface.GitResult{}, errors.New("no bound")
	case call.Args[0] == "ls-remote":
		r.listed++
		if r.heads != nil {
			return *r.heads, nil
		}
		return iface.GitResult{Stdout: originTestTip + "\trefs/heads/" + r.branch + "\n"}, nil
	case call.Args[0] == "push":
		r.pushed = append(r.pushed, strings.Join(call.Args, " "))
		if r.only != "" && !strings.HasSuffix(call.Args[len(call.Args)-1], "/"+r.only) {
			return iface.GitResult{}, nil
		}
		return r.push, nil
	case call.Args[2] == "--push":
		return iface.GitResult{Stdout: cmp.Or(r.pushes, "https://github.com/o/r") + "\n"}, nil
	}
	return iface.GitResult{Stdout: cmp.Or(r.fetch, "https://github.com/o/r") + "\n"}, nil
}

// originTestHost is a CodeHost double: how the --head and the --base read end. stop, when set, runs as
// the --head read does, and repos, when set, takes each call's -R.
type originTestHost struct {
	head, base iface.GhResult
	stop       func()
	repos      *[]string
}

func (h originTestHost) Run(ctx context.Context, args ...string) iface.GhResult {
	if _, ok := ctx.Deadline(); !ok {
		return iface.GhResult{Exit: -1, NoStart: errors.New("no deadline")}
	}
	if h.repos != nil {
		*h.repos = append(*h.repos, args[3])
	}
	if args[4] == "--base" {
		return h.base
	}
	if h.stop != nil {
		h.stop()
	}
	return h.head
}

// Each way a read or a delete can end, over one branch. If a read that was cut, never started or gave
// null passed as an answer, a full page passed as every PR, a limit on either read did not stop the run, a base branch were deleted, or
// a delete cut at its bound were called done, a row goes red.
func TestDeleteOriginEnds(t *testing.T) {
	ok := func(out string) iface.GhResult { return iface.GhResult{Stdout: []byte(out)} }
	fail := func(stderr string) iface.GhResult { return iface.GhResult{Exit: 1, Stderr: []byte(stderr)} }
	ended, none := ok(originTestEnded), ok("[]")
	const push = "push -q --force-with-lease=refs/heads/release/v1:" + originTestTip + " origin --delete refs/heads/release/v1"
	for _, tc := range []struct {
		name       string
		bases      string
		head, base iface.GhResult
		push       iface.GitResult
		line       string
		settled    bool
		pushed     string
	}{
		{"deleted", "main", ended, none, iface.GitResult{}, "deleted release/v1 (its PR MERGED at tip abcdef0)", true, push},
		{"a base branch", "main release/v1", ended, none, iface.GitResult{}, "kept release/v1: base_branches names it", true, ""},
		{"no state on the tip", "", ok(`[{"headRefOid":"` + originTestTip + `"}]`), none, iface.GitResult{}, "kept release/v1: no PR has its tip abcdef0", true, ""},
		{"the head read cut", "", iface.GhResult{Exit: -1, CutShort: true, Stdout: []byte(originTestEnded)}, none, iface.GitResult{}, "kept release/v1: its --head read did not end within 1m0s", false, ""},
		{"no gh", "", iface.GhResult{Exit: -1, NoStart: errors.New("x")}, none, iface.GitResult{}, "kept release/v1: its --head read failed: it gave no reason", false, ""},
		{"a full page of PRs", "", ok("[" + strings.Repeat(originTestEnded[1:len(originTestEnded)-1]+",", originMostPRs-1) + originTestEnded[1:]), none, iface.GitResult{}, "kept release/v1: its --head read gave 100 PRs, the most it asks for, so an open one may be missing", false, ""},
		{"the head read null", "", ok("null"), none, iface.GitResult{}, "kept release/v1: its --head read gave no JSON list", false, ""},
		{"the base read null", "", ended, ok("null"), iface.GitResult{}, "kept release/v1: its --base read gave no JSON list", false, ""},
		{"the base read an object", "", ended, ok(`{"message":"x"}`), iface.GitResult{}, "kept release/v1: its --base read gave no JSON list", false, ""},
		{"a limit on the head read", "", fail("You have exceeded a secondary rate limit."), none, iface.GitResult{}, "stopped at release/v1: GitHub's rate limit refused a read; 1 of 1 branches left unread", false, ""},
		{"a limit on the base read", "", ended, fail("HTTP 429: Too Many Requests"), iface.GitResult{}, "stopped at release/v1: GitHub's rate limit refused a read; 1 of 1 branches left unread", false, ""},
		{"the delete cut", "", ended, none, iface.GitResult{Code: -9, TimedOut: true}, "kept release/v1: its delete failed: git did not end within 1m0s, so what it did is not known", false, push},
		{"the delete refused", "", ended, none, iface.GitResult{Code: 1, Stderr: "To https://github.com/o/r\n ! [rejected] x (stale info)\n"}, "kept release/v1: its delete failed: ! [rejected] x (stale info)", false, push},
	} {
		repo := &originTestRepo{branch: "release/v1", push: tc.push}
		var out bytes.Buffer
		settled, err := DeleteOrigin(context.Background(), OriginDeps{Repo: repo, CodeHost: originTestHost{head: tc.head, base: tc.base},
			Project: "/p", Bases: tc.bases, Bound: time.Minute, Out: &out})
		line, _, _ := strings.Cut(out.String(), "\n")
		if err != nil || settled != tc.settled || line != tc.line || strings.Join(repo.pushed, ";") != tc.pushed {
			t.Errorf("%s: settled %v, %v, line %q, pushed %q; want %v, nil, %q, %q", tc.name, settled, err, line, repo.pushed, tc.settled, tc.line, tc.pushed)
		}
	}
}

// A signal in the first read stops the run there and deletes nothing, though that read had its answer.
// If the loop went on to the delete, this goes red.
func TestDeleteOriginStops(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	repo := &originTestRepo{branch: "board/x"}
	host := originTestHost{head: iface.GhResult{Stdout: []byte(originTestEnded)}, base: iface.GhResult{Stdout: []byte("[]")}, stop: cancel}
	var out bytes.Buffer
	settled, err := DeleteOrigin(ctx, OriginDeps{Repo: repo, CodeHost: host, Project: "/p", Bound: time.Minute, Out: &out})
	want := "stopped at board/x: a signal ended the run; 1 of 1 branches left unread\ndeleted 0 of 1 board and release branches on origin\n"
	if settled || err != nil || out.String() != want || len(repo.pushed) != 0 {
		t.Errorf("settled %v, %v, out %q, pushed %q; want false, nil, %q, none", settled, err, out.String(), repo.pushed, want)
	}
}

// The delete goes only to the repo the branches and PRs were read from, gh's -R holds no token, and an
// origin that is refused is never reached, as git's errors quote a URL's query. If a
// push URL of another repo passed, one that only holds the repo's name among them, a URL that is not read
// whole passed as it is, or one repo's https and ssh URLs read as two, a row goes red.
func TestDeleteOriginRepo(t *testing.T) {
	const none = "tidy: origin's URL names no GitHub repo, so nothing was deleted"
	const other = "tidy: origin pushes to another repo than it fetches from (git remote get-url --push --all origin), so nothing was deleted"
	for _, tc := range []struct{ name, fetch, pushes, repo, err string }{
		{"a token in both", "https://x:ghp_secret@github.com/o/r.git", "https://x:ghp_secret@github.com/o/r.git", "github.com/o/r", ""},
		{"a token under a scheme in capitals", "HTTPS://x:ghp_secret@github.com/o/r", "HTTPS://x:ghp_secret@github.com/o/r", "github.com/o/r", ""},
		{"a password with an @", "https://x:ghp@secret@github.com/o/r", "https://x:ghp@secret@github.com/o/r", "github.com/o/r", ""},
		{"a token with a slash", "https://x:ghp/secret@github.com/o/r", "https://x:ghp/secret@github.com/o/r", "", none},
		{"a token and no repo", "https://x:ghp_secret@github.com", "https://x:ghp_secret@github.com", "", none},
		{"a token in the query", "https://github.com/o/r?token=ghp_secret", "https://github.com/o/r?token=ghp_secret", "", none},
		{"a path on this machine", "/srv/O/r.git", "/srv/O/r.git", "/srv/O/r.git", ""},
		{"https to fetch, ssh to push", "https://github.com/o/r", "git@github.com:O/r.git", "github.com/o/r", ""},
		{"a fork to push", "https://github.com/o/r", "https://github.com/me/r", "", other},
		{"a second push URL", "https://github.com/o/r", "https://github.com/o/r\nhttps://github.com/me/r", "", other},
		{"another host", "https://ghe.example/o/r", "https://github.com/o/r", "", other},
		{"a host that ends in github.com", "https://github.com/o/r", "https://notgithub.com/o/r", "", other},
		{"a user that reads as the host", "https://github.com/o/r", "https://github.com@evil.example/o/r", "", other},
		{"a mirror at a path that names it", "https://github.com/o/r.git", "/backups/github.com/o/r.git", "", other},
		{"a file URL that names it", "https://github.com/o/r.git", "file:///github.com/o/r.git", "", other},
		{"a transport that ends in it", "https://github.com/o/r", "ext::relay git@github.com:o/r", "", other},
		{"a relative path that reads as it", "https://github.com/o/r", "github.com/o/r", "", other},
		{"local paths of another case", "/srv/o/r.git", "/srv/O/r.git", "", other},
		{"ssh's two forms", "ssh://git@github.com/o/r.git", "git@github.com:o/r", "github.com/o/r", ""},
	} {
		repo := &originTestRepo{branch: "board/x", fetch: tc.fetch, pushes: tc.pushes}
		var repos []string
		host := originTestHost{head: iface.GhResult{Stdout: []byte(originTestEnded)}, base: iface.GhResult{Stdout: []byte("[]")}, repos: &repos}
		var out bytes.Buffer
		_, err := DeleteOrigin(context.Background(), OriginDeps{Repo: repo, CodeHost: host, Project: "/p", Bound: time.Minute, Out: &out})
		said, wantRepos, wantCalls := "", tc.repo+";"+tc.repo, 1
		if err != nil {
			said = err.Error()
		}
		if tc.err != "" {
			wantRepos, wantCalls = "", 0
		}
		if said != tc.err || strings.Join(repos, ";") != wantRepos || repo.listed != wantCalls || len(repo.pushed) != wantCalls {
			t.Errorf("%s: error %q, gh's -R %q, %d ls-remotes, %d pushes; want %q, %q, %d of each", tc.name, said, repos, repo.listed, len(repo.pushed), tc.err, wantRepos, wantCalls)
		}
	}
}

// originTestAnswers is a CodeHost double over many branches: how each "<flag> <branch>" read ends, [] for one
// not in by, and every read it was asked.
type originTestAnswers struct {
	by    map[string]iface.GhResult
	asked []string
}

func (h *originTestAnswers) Run(_ context.Context, args ...string) iface.GhResult {
	read := args[4] + " " + args[5]
	h.asked = append(h.asked, read)
	if got, ok := h.by[read]; ok {
		return got
	}
	return iface.GhResult{Stdout: []byte("[]")}
}

// One run over nine branches, each with a tip of its own, beside refs that are no board/* or release/v* branch.
// If a kept branch lost its reason, a failed read or delete passed as settled, a limit's count named the
// branches read, a run went on past a limit or a failed ls-remote, or another ref were read, a case goes red.
func TestDeleteOriginManyBranches(t *testing.T) {
	branches := []string{"board/a", "board/b", "board/c", "board/d", "board/e", "board/f", "board/f2", "board/g", "release/v1.0.0"}
	tip := func(i int) string { return strings.Repeat(string(rune('a'+i)), len(originTestTip)) }
	pr := func(state, head string) string { return `{"state":"` + state + `","headRefOid":"` + head + `"}` }
	list := func(prs ...string) iface.GhResult {
		return iface.GhResult{Stdout: []byte("[" + strings.Join(prs, ",") + "]")}
	}
	failed := iface.GhResult{Exit: 1, Stderr: []byte("HTTP 502: Bad Gateway\n")}
	others := originTestOther + "\trefs/heads/main\n" + originTestOther + "\trefs/heads/story/h\n" +
		originTestOther + "\trefs/heads/release/next\n" + originTestOther + "\trefs/heads/me/board/x\n"
	heads, answers := others, map[string]iface.GhResult{}
	for i, b := range branches {
		heads += tip(i) + "\trefs/heads/" + b + "\n"
		answers["--head "+b] = list(pr(EndMerged, tip(i)))
	}
	answers["--head board/b"] = list(pr(EndClosed, tip(1)))
	answers["--head board/c"] = list(pr(EndMerged, tip(2)), pr(originOpen, tip(0)))
	answers["--base board/d"] = list(`{"number":7}`)
	answers["--head board/e"] = failed
	answers["--base board/f"] = failed
	answers["--base board/f2"] = iface.GhResult{Stdout: []byte("no JSON")}
	answers["--head release/v1.0.0"] = list(pr(EndMerged, tip(0)))
	limited := maps.Clone(answers)
	limited["--head board/c"] = iface.GhResult{Exit: 1, Stderr: []byte("GraphQL: API rate limit exceeded for user ID 1.\n")}

	const first = "deleted board/a (its PR MERGED at tip aaaaaaa)\ndeleted board/b (its PR CLOSED at tip bbbbbbb)\n"
	const count = "deleted 2 of 9 board and release branches on origin\n"
	const two = "--head board/a,--base board/a,--head board/b,--base board/b,--head board/c"
	for _, c := range []struct {
		name    string
		heads   iface.GitResult
		answers map[string]iface.GhResult
		out     string
		err     string
		settled bool
		asked   string
		pushed  string // each branch a delete was tried on, with its lease's tip
	}{
		{"every reason", iface.GitResult{Stdout: heads}, answers, first +
			"kept board/c: it has an open PR\n" +
			"kept board/d: an open PR is stacked on it\n" +
			"kept board/e: its --head read failed: HTTP 502: Bad Gateway\n" +
			"kept board/f: its --base read failed: HTTP 502: Bad Gateway\n" +
			"kept board/f2: its --base read gave no JSON list\n" +
			"kept board/g: its delete failed: ! [rejected] board/g (stale info)\n" +
			"kept release/v1.0.0: no PR has its tip iiiiiii\n" + count, "", false,
			two + ",--head board/d,--base board/d,--head board/e,--head board/f,--base board/f,--head board/f2,--base board/f2,--head board/g,--base board/g,--head release/v1.0.0",
			"board/a " + tip(0) + ",board/b " + tip(1) + ",board/g " + tip(7)},
		{"a limit at the third", iface.GitResult{Stdout: heads}, limited,
			first + "stopped at board/c: GitHub's rate limit refused a read; 7 of 9 branches left unread\n" + count, "", false, two,
			"board/a " + tip(0) + ",board/b " + tip(1)},
		{"a failed ls-remote", iface.GitResult{Code: 128, Stdout: heads, Stderr: "fatal: could not read from remote\n"}, answers,
			"", "tidy: git ls-remote failed, so nothing was deleted: fatal: could not read from remote", false, "", ""},
		{"no board or release branch", iface.GitResult{Stdout: others}, answers, "no board/* or release/v* branch on origin\n", "", true, "", ""},
	} {
		repo := &originTestRepo{heads: &c.heads, only: "board/g", push: iface.GitResult{Code: 1, Stderr: "To https://github.com/o/r\n ! [rejected] board/g (stale info)\n"}}
		host := &originTestAnswers{by: c.answers}
		var out bytes.Buffer
		settled, err := DeleteOrigin(context.Background(), OriginDeps{Repo: repo, CodeHost: host, Project: "/p", Bound: time.Minute, Out: &out})
		said := ""
		if err != nil {
			said = err.Error()
		}
		if out.String() != c.out || said != c.err || settled != c.settled {
			t.Errorf("%s: settled %v, error %q, printed:\n%s\nwant %v, %q and:\n%s", c.name, settled, said, out.String(), c.settled, c.err, c.out)
		}
		if asked := strings.Join(host.asked, ","); asked != c.asked {
			t.Errorf("%s: gh read %q; want %q", c.name, asked, c.asked)
		}
		var pushes []string
		for _, p := range strings.Split(c.pushed, ",") {
			if b, at, ok := strings.Cut(p, " "); ok {
				ref := originHeads + b
				pushes = append(pushes, "push -q --force-with-lease="+ref+":"+at+" origin --delete "+ref)
			}
		}
		if !slices.Equal(repo.pushed, pushes) {
			t.Errorf("%s: pushes %q; want %q", c.name, repo.pushed, pushes)
		}
	}
}
