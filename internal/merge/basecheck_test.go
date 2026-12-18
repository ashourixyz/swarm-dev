package merge

import (
	"cmp"
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The wants are bash's: merge_base_update's checks after the head moved (bin/lib/merge.sh, from
// `why="base merge unchecked:` to its esac), run with the real json, within and short_shas, on a stub gh
// with these answers, and the binary's `_ci-gate merged` for the merged mode (the PR shows the harness
// and its output). Each line is "ok <second parent>" or "refused: <merge_fail's text>".

var (
	bcH = strings.Repeat("a", 40) // the head before
	bcN = strings.Repeat("b", 40) // the head GitHub made
	bcS = strings.Repeat("c", 40) // its second parent
	bcT = strings.Repeat("d", 40) // a base tip past the second parent
	bcX = strings.Repeat("e", 40) // a commit that is neither
)

// bcWhy starts every refusal of a head that moved from bcH to bcN.
const bcWhy = "refused: base merge unchecked: https://github.com/o/r/pull/7's head moved from aaaaaaa to bbbbbbb"

// bcReview ends every refusal.
const bcReview = ": review the new head as for any new head"

// bcNotFound is what the stub gh writes for a path it has no answer for.
const bcNotFound = "gh: Not Found (HTTP 404)"

// basecheckHost answers gh api <path> from answers, keyed by the path after repos/o/r/, and fails
// as gh does on a 404 for any other. The read of hang waits until its context ends and is cut short.
// It counts the calls whose context has no deadline, or one further off than wait.
type basecheckHost struct {
	answers   map[string]string
	hang      string
	wait      time.Duration
	unbounded int
}

func (h *basecheckHost) Run(ctx context.Context, args ...string) iface.GhResult {
	if at, ok := ctx.Deadline(); !ok || time.Until(at) > h.wait {
		h.unbounded++
	}
	key := strings.TrimPrefix(args[len(args)-1], "repos/o/r/")
	if key == h.hang {
		<-ctx.Done()
		return iface.GhResult{Exit: -1, CutShort: true}
	}
	if out, ok := h.answers[key]; ok {
		return answered(out)
	}
	return failed(1, bcNotFound+"\n")
}

// bcCommit is a commit's answer: its committer, whether its signature is verified, and its parents.
func bcCommit(committer, verified string, parents ...string) string {
	ps := make([]string, len(parents))
	for i, p := range parents {
		ps[i] = `{"sha": "` + p + `"}`
	}
	return fmt.Sprintf(`{"committer": %s, "commit": {"verification": {"verified": %s}}, "parents": [%s]}`,
		committer, verified, strings.Join(ps, ", "))
}

// bcFiles is a compare's answer that lists each of names as modified.
func bcFiles(names ...string) string {
	fs := make([]string, len(names))
	for i, n := range names {
		fs[i] = fmt.Sprintf(`{"filename": "%s", "status": "modified", "sha": "blob-%s"}`, n, n)
	}
	return `{"files": [` + strings.Join(fs, ", ") + `]}`
}

// bcTip is a branch's answer whose tip is sha.
func bcTip(sha string) string { return `{"commit": {"sha": "` + sha + `"}}` }

// bcAnswers is GitHub's merge of main into the PR: web-flow's, verified, with parents bcH and bcS, main
// at bcS, and a merge that brings only main's base.txt, which the PR's pr.txt is not.
func bcAnswers() map[string]string {
	return map[string]string{
		"commits/" + bcN:               bcCommit(`{"login": "web-flow"}`, "true", bcH, bcS),
		"branches/main":                bcTip(bcS),
		"compare/" + bcH + "..." + bcN: bcFiles("base.txt"),
		"compare/" + bcH + "..." + bcS: bcFiles("base.txt"),
		"compare/" + bcS + "..." + bcH: bcFiles("pr.txt"),
	}
}

// If a check were dropped or loosened (the SHA's form, the committer, the verified signature, the
// parents, the second parent on the base, the merged mode), the head it guards would come back ok; if
// the base were not quoted, a tip that is the second parent compared, or a refusal reworded, or the
// deadline read as any other error, its line would differ from bash's: each goes red. Every read must
// run under a deadline no further off than the wait.
func TestNewHeadCheckIsBashs(t *testing.T) {
	onT := func(status string) func(map[string]string) {
		return func(a map[string]string) {
			a["branches/main"] = bcTip(bcT)
			if status != "" {
				a["compare/"+bcS+"..."+bcT] = `{"status": "` + status + `"}`
			}
		}
	}
	commit := func(body string) func(map[string]string) {
		return func(a map[string]string) { a["commits/"+bcN] = body }
	}
	drop := func(key string) func(map[string]string) { return func(a map[string]string) { delete(a, key) } }
	for _, c := range []struct {
		name       string
		edit       func(map[string]string)
		new, base  string // bcN and main when ""
		hang, want string
		wait       time.Duration // 5 s when 0
	}{
		{name: "the tip", want: "ok " + bcS},
		{name: "the tip of a base with a slash", base: "rel/1", want: "ok " + bcS, edit: func(a map[string]string) {
			a["branches/rel%2F1"] = a["branches/main"]
			delete(a, "branches/main")
		}},
		{name: "ahead", edit: onT("ahead"), want: "ok " + bcS},
		{name: "identical", edit: onT("identical"), want: "ok " + bcS},
		{name: "no SHA", new: bcN[:39], want: bcWhy + ", not a commit SHA" + bcReview},
		{name: "commit unreadable", edit: drop("commits/" + bcN), want: bcWhy + ", and gh cannot read its parents" + bcReview},
		{name: "committer wrong", edit: commit(bcCommit(`{"login": "someone"}`, "true", bcH, bcS)),
			want: bcWhy + ", which GitHub did not make (committer someone, signature verified; GitHub's own merges are web-flow's, verified)" + bcReview},
		{name: "no committer", edit: commit(bcCommit("null", "false", bcH, bcS)),
			want: bcWhy + ", which GitHub did not make (committer -, signature unverified; GitHub's own merges are web-flow's, verified)" + bcReview},
		{name: "unverified", edit: commit(bcCommit(`{"login": "web-flow"}`, "false", bcH, bcS)),
			want: bcWhy + ", which GitHub did not make (committer web-flow, signature unverified; GitHub's own merges are web-flow's, verified)" + bcReview},
		{name: "verified a string", edit: commit(bcCommit(`{"login": "web-flow"}`, `"true"`, bcH, bcS)),
			want: bcWhy + ", which GitHub did not make (committer web-flow, signature unverified; GitHub's own merges are web-flow's, verified)" + bcReview},
		{name: "three parents", edit: commit(bcCommit(`{"login": "web-flow"}`, "true", bcH, bcS, bcX)),
			want: bcWhy + ", whose parents (aaaaaaa ccccccc eeeeeee) are not aaaaaaa then a commit on main" + bcReview},
		{name: "first parent not head", edit: commit(bcCommit(`{"login": "web-flow"}`, "true", bcX, bcS)),
			want: bcWhy + ", whose parents (eeeeeee ccccccc) are not aaaaaaa then a commit on main" + bcReview},
		{name: "one parent", edit: commit(bcCommit(`{"login": "web-flow"}`, "true", bcH)),
			want: bcWhy + ", whose parents (aaaaaaa) are not aaaaaaa then a commit on main" + bcReview},
		{name: "no parents", edit: commit(bcCommit(`{"login": "web-flow"}`, "true")),
			want: bcWhy + ", whose parents (none) are not aaaaaaa then a commit on main" + bcReview},
		{name: "second parent no SHA", edit: commit(bcCommit(`{"login": "web-flow"}`, "true", bcH, bcS[:39])),
			want: bcWhy + ", whose parents (aaaaaaa ccccccc) are not aaaaaaa then a commit on main" + bcReview},
		{name: "tip unreadable", edit: drop("branches/main"),
			want: bcWhy + ", and gh cannot read main's head to check its second parent ccccccc" + bcReview},
		{name: "compare unreadable", edit: onT(""),
			want: bcWhy + ", and gh cannot tell whether its second parent ccccccc is on main" + bcReview},
		{name: "behind", edit: onT("behind"),
			want: bcWhy + ", whose second parent ccccccc is not on main (compared with main's head ddddddd: behind)" + bcReview},
		{name: "diverged", edit: onT("diverged"),
			want: bcWhy + ", whose second parent ccccccc is not on main (compared with main's head ddddddd: diverged)" + bcReview},
		{name: "merged red", edit: func(a map[string]string) { a["compare/"+bcH+"..."+bcN] = bcFiles("base.txt", "extra.txt") },
			want: bcWhy + ", which cannot be shown to bring only main's ccccccc: extra.txt (a file the PR changes too, or not as ccccccc has it)" + bcReview},
		{name: "merged red on the PR's file", edit: func(a map[string]string) {
			a["compare/"+bcH+"..."+bcN], a["compare/"+bcH+"..."+bcS] = bcFiles("pr.txt"), bcFiles("pr.txt")
		}, want: bcWhy + ", which cannot be shown to bring only main's ccccccc: pr.txt (a file the PR changes too, or not as ccccccc has it)" + bcReview},
		{name: "merged past its deadline", hang: "compare/" + bcH + "..." + bcN, wait: time.Second,
			want: bcWhy + ", and gh did not say within 1s what it changes" + bcReview},
		{name: "merged unreadable", edit: drop("compare/" + bcH + "..." + bcN),
			want: bcWhy + ", and what it changes cannot be read (gh api repos/o/r/compare/" + bcH + "..." + bcN + ": " + bcNotFound + ")" + bcReview},
	} {
		answers := bcAnswers()
		if c.edit != nil {
			c.edit(answers)
		}
		h := NewHead{Repo: "o/r", URL: "https://github.com/o/r/pull/7", Head: bcH, New: c.new, Base: c.base, Wait: c.wait}
		h.New, h.Base, h.Wait = cmp.Or(h.New, bcN), cmp.Or(h.Base, "main"), cmp.Or(h.Wait, 5*time.Second)
		host := &basecheckHost{answers: answers, hang: c.hang, wait: h.Wait}
		second, err := NewHeadCheck(Deps{Host: host, Context: t.Context()}, h)
		got := "ok " + second
		if err != nil {
			got = "refused: " + err.Error()
		}
		if got != c.want || host.unbounded != 0 {
			t.Errorf("%s:\n got %s\nwant %s\n(%d reads with no deadline within %s)", c.name, got, c.want, host.unbounded, h.Wait)
		}
	}
}

// If ShortSHAs cut to another length, joined with another separator, or said nothing for none, its
// line would differ from bash's short_shas: this goes red.
func TestShortSHAsIsBashs(t *testing.T) {
	for _, c := range []struct {
		shas []string
		want string
	}{
		{nil, "none"},
		{[]string{bcH}, "aaaaaaa"},
		{[]string{bcH, bcS, bcX}, "aaaaaaa ccccccc eeeeeee"},
	} {
		if got := ShortSHAs(c.shas); got != c.want {
			t.Errorf("ShortSHAs(%q) = %q, want %q", c.shas, got, c.want)
		}
	}
}
