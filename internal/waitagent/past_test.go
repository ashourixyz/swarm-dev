package waitagent

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// pastOld and pastNew are the commit a wait --past looks past and the builder's next one; pastNewer is
// a commit made after pastNew. pastDirty is git status --porcelain over a worktree with an untracked
// file, as the bash's tests/wait_past_test.sh leaves one.
const (
	pastOld   = "e3378ccb0ba47efefde4cf59412e4546c3ca0377"
	pastNew   = "1f0d4c9a7b2e8d3f6a5c4b3a2918f7e6d5c4b3a2"
	pastNewer = "9a8b7c6d5e4f3a2b1c0d9e8f7a6b5c4d3e2f1a0b"
	pastDirty = "?? dirty\n"
	pastBoard = "/p/docs"
	pastBound = 10 * time.Second
)

// pastRepo is git for Target and Pushed: rev-parse HEAD gives heads in turn (the last one again once
// they run out), status --porcelain gives statuses in turn, and remote get-url gives origin, or exits
// 2 with no origin. cut, when set, cuts every status read at its bound. It logs each call.
type pastRepo struct {
	heads, statuses []string
	origin          string
	cut             bool
	calls           []iface.GitCall
}

func (r *pastRepo) Run(c iface.GitCall) (iface.GitResult, error) {
	r.calls = append(r.calls, c)
	switch strings.Join(c.Args, " ") {
	case "rev-parse HEAD":
		h := r.heads[0]
		if len(r.heads) > 1 {
			r.heads = r.heads[1:]
		}
		return iface.GitResult{Stdout: h + "\n"}, nil
	case "status --porcelain":
		if r.cut {
			return iface.GitResult{Code: -9, TimedOut: true}, nil
		}
		s := r.statuses[0]
		if len(r.statuses) > 1 {
			r.statuses = r.statuses[1:]
		}
		return iface.GitResult{Stdout: s}, nil
	case "remote get-url origin":
		if r.origin == "" {
			return iface.GitResult{Code: 2, Stderr: "error: No such remote 'origin'\n"}, nil
		}
		return iface.GitResult{Stdout: r.origin + "\n"}, nil
	}
	return iface.GitResult{}, errors.New("pastRepo: unexpected git " + strings.Join(c.Args, " "))
}

func (*pastRepo) RunSigner(iface.SignerCall) (iface.SignerResult, error) {
	panic("pastRepo: RunSigner")
}
func (*pastRepo) LookPath(string) (string, error)                { panic("pastRepo: LookPath") }
func (*pastRepo) Probe(iface.Probe, time.Duration) (bool, error) { panic("pastRepo: Probe") }

// pastHost is gh: pr view prints head and a newline (what --jq .headRefOid prints) and exits exit. It logs each call's args and its bound, rounded to the second.
type pastHost struct {
	head   string
	exit   int
	calls  [][]string
	bounds []time.Duration
}

func (h *pastHost) Run(ctx context.Context, args ...string) iface.GhResult {
	h.calls = append(h.calls, args)
	dl, _ := ctx.Deadline()
	h.bounds = append(h.bounds, time.Until(dl).Round(time.Second))
	return iface.GhResult{Stdout: []byte(h.head + "\n"), Exit: h.exit}
}

// pastNow is the fake clock Pushed reads.
var pastNow = time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)

// pastDeps is a board with stories s1 (repo svc, worktree there), s3 (no worktree), review-s1, sbad
// (a bad repo) and sno (a repo with no origin), and an agents.tsv naming review-s1 a review agent.
func pastDeps(r *pastRepo, h *pastHost) PastDeps {
	files := map[string]string{"s1": "svc", "s3": "svc", "review-s1": "svc", "sbad": "bad/x", "sno": "noorig"}
	return PastDeps{
		Board:  pastBoard,
		Agents: "2026-11-01\tcode\ts1\tclaude\topus\thigh\tsess-s1\n2026-11-01\treview\treview-s1\tclaude\topus\thigh\tsess-r\n",
		IsFile: func(p string) bool {
			_, ok := files[strings.TrimSuffix(strings.TrimPrefix(p, pastBoard+"/stories/"), ".md")]
			return ok
		},
		StoryRepo: func(f string) string {
			return files[strings.TrimSuffix(strings.TrimPrefix(f, pastBoard+"/stories/"), ".md")]
		},
		RepoDir: func(name string) (string, error) {
			if strings.Contains(name, "/") {
				return "", errors.New("bad repo '" + name + "'")
			}
			return "/r/" + name, nil
		},
		WorktreeFor: func(src, slug string) string { return src + "-wt/" + slug },
		IsDir:       func(p string) bool { return p == "/r/svc-wt/s1" || p == "/r/noorig-wt/sno" },
		Repo:        r,
		GitBound:    pastBound,
		Host:        h,
		Now:         func() time.Time { return pastNow },
	}
}

// pastS1 is what Target gives for s1.
var pastS1 = PastTarget{Sha: pastOld, Worktree: "/r/svc-wt/s1", Branch: "story/s1", Origin: "git@github.com:o/svc.git"}

// Each refusal's text is the bash's, recorded from past_target's die lines (less die's "swarm: "). If
// Target drops a refusal, changes its words, or reads git before the origin, this goes red.
func TestPastTargetRefusals(t *testing.T) {
	form := "wait [--stall] --past <sha> <slug>"
	for _, c := range []struct{ slug, sha, name, want string }{
		{"s1", pastOld[:12], "s1", form + ": <sha> is a full 40-character commit sha, not '" + pastOld[:12] + "'"},
		{"s1", strings.ToUpper(pastOld), "s1", form + ": <sha> is a full 40-character commit sha, not '" + strings.ToUpper(pastOld) + "'"},
		{"conduct-e", pastOld, "conduct-e", form + " waits on a builder, not the conductor conduct-e"},
		{"review-s1", pastOld, "review-s1", form + " waits on a builder, not the review agent review-s1"},
		{"nosuch", pastOld, "nosuch", form + " waits on a story's builder: no story file /p/docs/stories/nosuch.md"},
		{"Bad/slug", pastOld, "Bad/slug", form + " waits on a story's builder: no story file /p/docs/stories/Bad/slug.md"},
		{"s3", pastOld, "s3", form + " waits on a story's builder: s3 has no worktree at /r/svc-wt/s3"},
		{"sbad", pastOld, "sbad", form + ": sbad: bad repo 'bad/x'"},
		{"sno", pastOld, "sno", form + ": sno: /r/noorig has no origin to read the PR's head from"},
	} {
		r := &pastRepo{}
		_, err := Target(c.slug, c.sha, c.name, pastDeps(r, &pastHost{}))
		if err == nil || err.Error() != c.want {
			t.Errorf("Target(%q, %q, %q) = %v, want %q", c.slug, c.sha, c.name, err, c.want)
		}
		if c.slug != "sno" && len(r.calls) != 0 {
			t.Errorf("Target(%q) ran git %v before its refusal", c.slug, r.calls)
		}
	}
}

// A finished conductor (conduct-e-done) and a review-* story whose agent is no review agent are
// builders' names, as the bash lets them by. If Target refuses either, or gets a field wrong, this goes red.
func TestPastTargetGivesTheStory(t *testing.T) {
	r := &pastRepo{origin: pastS1.Origin}
	got, err := Target("s1", pastOld, "s1", pastDeps(r, &pastHost{}))
	if err != nil || got != pastS1 {
		t.Errorf("Target(s1) = %+v, %v; want %+v", got, err, pastS1)
	}
	want := []iface.GitCall{{Dir: "/r/svc", Bound: pastBound, Args: []string{"remote", "get-url", "origin"}}}
	if !slices.EqualFunc(r.calls, want, pastSameCall) {
		t.Errorf("Target ran git %+v, want %+v", r.calls, want)
	}
	if _, err := Target("s1", pastOld, "conduct-e-done2", pastDeps(r, &pastHost{})); err != nil {
		t.Errorf("Target named conduct-e-done2 = %v, want no refusal", err)
	}
	d := pastDeps(r, &pastHost{})
	d.Agents = "2026-11-01\tcode\treview-s1\tclaude\topus\thigh\tsess-r\n"
	if _, err := Target("review-s1", pastOld, "review-s1", d); !strings.Contains(pastErrText(err), "no worktree") {
		t.Errorf("Target(review-s1) by a code agent = %v, want it past the review refusal", err)
	}
}

// A conduct-* name is a conductor's or a story's builder's by the role on its newest agents.tsv line,
// and a conductor's with no line. If Target goes by the name alone, or by an older line, this goes red.
func TestPastTargetConductSlug(t *testing.T) {
	const name = "conduct-x"
	refusal := pastForm + " waits on a builder, not the conductor " + name
	for _, c := range []struct{ what, agents, want string }{
		{"its builder", builderLine("code", name), ""},
		{"its stepped-up builder", builderLine("code", name) + builderLine("escalate", name), ""},
		{"a builder after a conductor", builderLine("conduct", name) + builderLine("code", name), ""},
		{"a conductor", builderLine("conduct", name), refusal},
		{"a conductor after a builder", builderLine("code", name) + builderLine("conduct", name), refusal},
		{"no line", builderLine("code", "s1"), refusal},
	} {
		d := pastDeps(&pastRepo{origin: pastS1.Origin}, &pastHost{})
		d.Agents = c.agents
		d.IsFile = func(p string) bool { return p == pastBoard+"/stories/"+name+".md" }
		d.StoryRepo = func(string) string { return "svc" }
		d.IsDir = func(p string) bool { return p == "/r/svc-wt/"+name }
		want := PastTarget{}
		if c.want == "" {
			want = PastTarget{Sha: pastOld, Worktree: "/r/svc-wt/" + name, Branch: "story/" + name, Origin: pastS1.Origin}
		}
		got, err := Target(name, pastOld, name, d)
		if got != want || pastErrText(err) != c.want {
			t.Errorf("Target(%s), %s = %+v, %q; want %+v, %q", name, c.what, got, pastErrText(err), want, c.want)
		}
	}
}

func pastErrText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func pastSameCall(a, b iface.GitCall) bool {
	return a.Dir == b.Dir && a.Bound == b.Bound && slices.Equal(a.Args, b.Args)
}

// pastPushed runs Pushed for s1 with deadline left from pastNow.
func pastPushed(r *pastRepo, h *pastHost, left time.Duration) (string, bool) {
	return Pushed(pastS1, pastNow.Add(left), pastDeps(r, h))
}

// HEAD still at the sha: not pushed, and gh is never asked. If Pushed asks gh first, or takes an
// unmoved HEAD as pushed, this goes red.
func TestPastPushedHeadUnmoved(t *testing.T) {
	r, h := &pastRepo{heads: []string{pastOld}, statuses: []string{""}}, &pastHost{head: pastOld}
	if at, ok := pastPushed(r, h, time.Minute); ok || at != "" {
		t.Errorf("Pushed at an unmoved HEAD = %q, %v; want not pushed", at, ok)
	}
	if len(h.calls) != 0 {
		t.Errorf("Pushed at an unmoved HEAD asked gh %v", h.calls)
	}
}

// A HEAD that is not 40 hex (a failed or odd rev-parse) is not pushed either.
func TestPastPushedHeadNotSha(t *testing.T) {
	r, h := &pastRepo{heads: []string{"HEAD"}, statuses: []string{""}}, &pastHost{head: "HEAD"}
	if _, ok := pastPushed(r, h, time.Minute); ok || len(h.calls) != 0 {
		t.Errorf("Pushed at HEAD %q = %v with gh %v; want not pushed, no gh", "HEAD", ok, h.calls)
	}
}

// A new commit with uncommitted changes on top: not pushed, and gh is never asked. If Pushed asks gh
// on a dirty tree, this goes red.
func TestPastPushedDirtyTree(t *testing.T) {
	r, h := &pastRepo{heads: []string{pastNew}, statuses: []string{pastDirty}}, &pastHost{head: pastNew}
	if _, ok := pastPushed(r, h, time.Minute); ok {
		t.Error("Pushed over a dirty tree = true, want false")
	}
	if len(h.calls) != 0 {
		t.Errorf("Pushed over a dirty tree asked gh %v", h.calls)
	}
}

// A status read cut at its bound reads as not clean, and gh is never asked.
func TestPastPushedStatusCut(t *testing.T) {
	r, h := &pastRepo{heads: []string{pastNew}, cut: true}, &pastHost{head: pastNew}
	if _, ok := pastPushed(r, h, time.Minute); ok || len(h.calls) != 0 {
		t.Errorf("Pushed with git status cut = %v with gh %v; want not pushed, no gh", ok, h.calls)
	}
}

// A commit the PR's head does not name yet (the PR behind it), or a gh that fails: not pushed.
func TestPastPushedPRBehind(t *testing.T) {
	r, h := &pastRepo{heads: []string{pastNew}, statuses: []string{""}}, &pastHost{head: pastOld}
	if _, ok := pastPushed(r, h, time.Minute); ok || len(h.calls) != 1 {
		t.Errorf("Pushed with the PR behind = %v after %d gh calls; want not pushed after 1", ok, len(h.calls))
	}
	r, h = &pastRepo{heads: []string{pastNew}, statuses: []string{""}}, &pastHost{head: pastNew, exit: 1}
	if _, ok := pastPushed(r, h, time.Minute); ok {
		t.Error("Pushed with gh failing = true, want false")
	}
}

// A clean new commit the PR's head names: pushed, with that commit. gh is asked once, with the bash's
// argv, and every git call runs in the worktree under the git bound: HEAD and status, then both again.
func TestPastPushed(t *testing.T) {
	r, h := &pastRepo{heads: []string{pastNew}, statuses: []string{""}}, &pastHost{head: pastNew}
	if at, ok := pastPushed(r, h, time.Minute); !ok || at != pastNew {
		t.Errorf("Pushed = %q, %v; want %q, true", at, ok, pastNew)
	}
	wantGh := [][]string{{"pr", "view", "story/s1", "-R", pastS1.Origin, "--json", "headRefOid", "--jq", ".headRefOid"}}
	if !slices.EqualFunc(h.calls, wantGh, slices.Equal) {
		t.Errorf("gh calls = %q, want %q", h.calls, wantGh)
	}
	head, status := []string{"rev-parse", "HEAD"}, []string{"status", "--porcelain"}
	var want []iface.GitCall
	for _, a := range [][]string{head, status, head, status} {
		want = append(want, iface.GitCall{Dir: pastS1.Worktree, Bound: pastBound, Args: a})
	}
	if !slices.EqualFunc(r.calls, want, pastSameCall) {
		t.Errorf("git calls = %+v, want %+v", r.calls, want)
	}
}

// The builder commits, or edits, while gh answers: the PR's head names the commit read before gh, but
// HEAD has moved past it, or the tree is no longer clean, so it is not pushed. If Pushed drops the
// second HEAD read or the second status read, this goes red.
func TestPastPushedChangedWhileGhAnswered(t *testing.T) {
	r, h := &pastRepo{heads: []string{pastNew, pastNewer}, statuses: []string{""}}, &pastHost{head: pastNew}
	if at, ok := pastPushed(r, h, time.Minute); ok {
		t.Errorf("Pushed with a commit made while gh answered = %q, true; want not pushed", at)
	}
	r, h = &pastRepo{heads: []string{pastNew}, statuses: []string{"", pastDirty}}, &pastHost{head: pastNew}
	if at, ok := pastPushed(r, h, time.Minute); ok {
		t.Errorf("Pushed with an edit made while gh answered = %q, true; want not pushed", at)
	}
}

// gh's bound is PAST_GH_WAIT (30 s) with 40 s left, the time left rounded up to the second with 12 s
// and 11.2 s left, and PAST_GH_MIN (5 s) with 1 s left or the deadline passed. If Pushed drops either
// clamp or the rounding, this goes red.
func TestPastPushedGhBound(t *testing.T) {
	for _, c := range []struct {
		left, want time.Duration
	}{
		{40 * time.Second, PastGhWait},
		{12 * time.Second, 12 * time.Second},
		{11200 * time.Millisecond, 12 * time.Second},
		{time.Second, PastGhMin},
		{-3 * time.Second, PastGhMin},
	} {
		r, h := &pastRepo{heads: []string{pastNew}, statuses: []string{""}}, &pastHost{head: pastNew}
		pastPushed(r, h, c.left)
		if len(h.bounds) != 1 || h.bounds[0] != c.want {
			t.Errorf("with %v left, gh's bounds = %v, want [%v]", c.left, h.bounds, c.want)
		}
	}
}

// Off a wait --past (no sha) it is false, and reads nothing.
func TestPastPushedNoSha(t *testing.T) {
	r, h := &pastRepo{heads: []string{pastNew}, statuses: []string{""}}, &pastHost{head: pastNew}
	if _, ok := Pushed(PastTarget{}, pastNow, pastDeps(r, h)); ok || len(r.calls)+len(h.calls) != 0 {
		t.Errorf("Pushed with no sha = %v after git %v and gh %v; want false, nothing run", ok, r.calls, h.calls)
	}
}
