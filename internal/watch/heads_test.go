package watch

import (
	"slices"
	"testing"
)

// headsTestSha is a 40-character head, so a record or line that keeps all of it where bash keeps 7
// characters shows.
const headsTestSha = "a1b2c3d4e5f60718293a4b5c6d7e8f9012345678"

// headsTestFake is one case's answers to Head's reads, with the reads counted.
type headsTestFake struct {
	findings   string // a's findings file
	headFile   string // a's .head file
	baseMerged bool   // the head is a base merge
	mergeable  string
	total      int
	pending    int
	runsFail   bool
	queued     string // queued_line's answer
	ladder     bool   // the ladder's answer; nil Ladder when false

	mergeReads int
}

// rule is Head's rule for a scoped watch over f's answers, as the frame gives AGENT_KINDS and
// WATCH_STALL_SECS's default.
func (f *headsTestFake) rule() HeadRule {
	r := HeadRule{
		Scoped: true, AgentKinds: "code docs chore", StallSecs: 600,
		Kind: func(slug string) (string, bool) {
			k, ok := headsTestStories[slug]
			return k, ok
		},
		Reviews:    func(string) (string, string) { return f.findings, f.headFile },
		BaseMerged: func(string, string) bool { return f.baseMerged },
		Mergeable: func() string {
			f.mergeReads++
			return f.mergeable
		},
		Runs:   func() (int, int, bool) { return f.total, f.pending, !f.runsFail },
		Queued: func() string { return f.queued },
	}
	if f.ladder {
		r.Ladder = func() bool { return true }
	}
	return r
}

// headsTestStories is the board the recording ran on: a (code), d (lead) and a fix-main story (code).
var headsTestStories = map[string]string{"a": "code", "d": "lead", "fix-main-abc1234": "code"}

// headsTestQueued is a queued_line answer for a's PR.
const headsTestQueued = "queued: o/svc #1 story/a green 12m with no review on a1b2c3d"

// Each want below is what bash's watch_prs printed and appended to watch-seen for the same row, seen and
// reads, recorded by running it for one poll with its other reads stubbed (see the PR). If Head stops
// saying an opened PR, says it twice, or says a lead story's, a fix-main story's, a reviewed head's or a
// base merge's, an opened row goes red. If it says a conflict, a finished head or a stall twice, or a
// base-merged head's finish, a seen row does. If the queued record keeps more than 7 characters of the
// sha, or the queued line comes twice, a queued row does. If the opened rule stops coming before the
// conflict, the "opened before its conflict" row does.
func TestHeadSaysEachLineAsBashDoes(t *testing.T) {
	a := HeadPR{Repo: "o/svc", Number: 1, Sha: headsTestSha, Branch: "story/a", Age: 30}
	opened := []string{"opened o/svc#1"}
	withSeen := func(recs ...string) []string { return append(slices.Clone(opened), recs...) }
	on := func(pr HeadPR, f func(*HeadPR)) HeadPR { f(&pr); return pr }
	for _, c := range []struct {
		name string
		pr   HeadPR
		seen []string
		f    headsTestFake
		want HeadResult
	}{
		{name: "a PR first seen open is said opened", pr: a,
			f:    headsTestFake{mergeable: "MERGEABLE", total: 1, pending: 1},
			want: HeadResult{Line: "o/svc #1 story/a opened", Add: opened, Opened: true, Return: true}},
		{name: "a PR said opened is not said again", pr: a, seen: opened,
			f: headsTestFake{mergeable: "MERGEABLE", total: 1, pending: 1}},
		{name: "a lead story's PR is never said opened", pr: on(a, func(p *HeadPR) { p.Number, p.Branch = 2, "story/d" }),
			f: headsTestFake{mergeable: "MERGEABLE", total: 1, pending: 1}},
		{name: "a fix-main story's PR is never said opened", pr: on(a, func(p *HeadPR) { p.Number, p.Branch = 3, "story/fix-main-abc1234" }),
			f: headsTestFake{mergeable: "MERGEABLE", total: 1, pending: 1}},
		{name: "a head the findings file names is not said opened", pr: a,
			f: headsTestFake{findings: "head: " + headsTestSha + "\n", mergeable: "MERGEABLE", total: 1, pending: 1}},
		{name: "a head the .head file holds is not said opened", pr: a,
			f: headsTestFake{headFile: headsTestSha, mergeable: "MERGEABLE", total: 1, pending: 1}},
		{name: "a base merge is not said opened", pr: a,
			f: headsTestFake{baseMerged: true, mergeable: "MERGEABLE", total: 1, pending: 1}},
		{name: "a PR first seen open is said opened before its conflict", pr: a,
			f:    headsTestFake{mergeable: "CONFLICTING", total: 1, pending: 1},
			want: HeadResult{Line: "o/svc #1 story/a opened", Add: opened, Opened: true, Return: true}},
		{name: "a conflict is said", pr: a, seen: opened,
			f:    headsTestFake{mergeable: "CONFLICTING", total: 1, pending: 1},
			want: HeadResult{Line: "o/svc #1 story/a CONFLICTS with its base", Add: []string{"conflict " + headsTestSha}, Return: true}},
		{name: "a conflict said is not said again", pr: a, seen: withSeen("conflict " + headsTestSha),
			f: headsTestFake{mergeable: "CONFLICTING", total: 1, pending: 1}},
		{name: "a lead story's conflict is said", pr: on(a, func(p *HeadPR) { p.Number, p.Branch = 4, "story/d" }),
			f:    headsTestFake{mergeable: "CONFLICTING", total: 1, pending: 1},
			want: HeadResult{Line: "o/svc #4 story/d CONFLICTS with its base", Add: []string{"conflict " + headsTestSha}, Return: true}},
		{name: "a finished head is said", pr: a, seen: opened,
			f:    headsTestFake{mergeable: "MERGEABLE", total: 2},
			want: HeadResult{Line: "o/svc #1 story/a checks finished on a1b2c3d", Add: []string{"done " + headsTestSha}, Return: true}},
		{name: "a finished head said is not said again", pr: a, seen: withSeen("done " + headsTestSha),
			f: headsTestFake{mergeable: "MERGEABLE", total: 2}},
		{name: "a base-merged finished head is marked done with no line", pr: a, seen: opened,
			f:    headsTestFake{baseMerged: true, mergeable: "MERGEABLE", total: 2},
			want: HeadResult{Add: []string{"done " + headsTestSha}}},
		{name: "a head with no checks for WATCH_STALL_SECS is not yet stalled", pr: on(a, func(p *HeadPR) { p.Age = 600 }), seen: opened,
			f: headsTestFake{mergeable: "MERGEABLE"}},
		{name: "a head with no checks past WATCH_STALL_SECS is said stalled", pr: on(a, func(p *HeadPR) { p.Age = 601 }), seen: opened,
			f:    headsTestFake{mergeable: "MERGEABLE"},
			want: HeadResult{Line: "o/svc #1 story/a has had no checks for 601s", Add: []string{"stall " + headsTestSha}, Return: true}},
		{name: "a stall said is not said again", pr: on(a, func(p *HeadPR) { p.Age = 601 }), seen: withSeen("stall " + headsTestSha),
			f: headsTestFake{mergeable: "MERGEABLE"}},
		{name: "a finished head's queued line is passed through", pr: a, seen: withSeen("done " + headsTestSha),
			f:    headsTestFake{mergeable: "MERGEABLE", total: 2, queued: headsTestQueued},
			want: HeadResult{Line: headsTestQueued, Add: []string{"queued a1b2c3d"}, Return: true}},
		{name: "a queued line is passed through once per sha7", pr: a, seen: withSeen("done "+headsTestSha, "queued a1b2c3d"),
			f: headsTestFake{mergeable: "MERGEABLE", total: 2, queued: headsTestQueued}},
		{name: "a finished head that conflicts is said conflicting, not queued", pr: a, seen: withSeen("done " + headsTestSha),
			f:    headsTestFake{mergeable: "CONFLICTING", total: 2, queued: headsTestQueued},
			want: HeadResult{Line: "o/svc #1 story/a CONFLICTS with its base", Add: []string{"conflict " + headsTestSha}, Return: true}},
		{name: "a finished head whose mergeable state is unknown is not queued", pr: a, seen: withSeen("done " + headsTestSha),
			f: headsTestFake{mergeable: "UNKNOWN", total: 2, queued: headsTestQueued}},
		{name: "a head done and queued is read for no conflict", pr: a, seen: withSeen("done "+headsTestSha, "queued a1b2c3d"),
			f: headsTestFake{mergeable: "CONFLICTING", total: 2, queued: headsTestQueued}},
	} {
		got := Head(c.f.rule(), c.pr, c.seen)
		if got.Line != c.want.Line || !slices.Equal(got.Add, c.want.Add) || got.Opened != c.want.Opened || got.Return != c.want.Return {
			t.Errorf("%s: Head = %+v, want %+v", c.name, got, c.want)
		}
	}
}

// If Head reads the mergeable state twice for one PR, or reads it on a head recorded done and queued,
// each poll spends a read bash never made.
func TestHeadReadsMergeableOnceAtMost(t *testing.T) {
	a := HeadPR{Repo: "o/svc", Number: 1, Sha: headsTestSha, Branch: "story/a", Age: 30}
	for _, c := range []struct {
		name string
		seen []string
		want int
	}{
		{"a finished head's queued check reuses the conflict read", []string{"opened o/svc#1", "done " + headsTestSha}, 1},
		{"a head done and queued is not read", []string{"opened o/svc#1", "done " + headsTestSha, "queued a1b2c3d"}, 0},
		{"a head recorded conflicting and done is read once, for its queued line", []string{"opened o/svc#1", "conflict " + headsTestSha, "done " + headsTestSha}, 1},
	} {
		f := headsTestFake{mergeable: "MERGEABLE", total: 2}
		Head(f.rule(), a, c.seen)
		if f.mergeReads != c.want {
			t.Errorf("%s: %d mergeable reads, want %d", c.name, f.mergeReads, c.want)
		}
	}
}

// If Head reads the check runs before the ladder, or says a finish past a ladder that stepped up, the
// watch says two things of one head; if it judges on after a failed check-run read, it says a stall
// bash counts as unknown.
func TestHeadStopsAtTheLadderAndAFailedRead(t *testing.T) {
	a := HeadPR{Repo: "o/svc", Number: 1, Sha: headsTestSha, Branch: "story/a", Age: 900}
	seen := []string{"opened o/svc#1"}
	f := headsTestFake{mergeable: "MERGEABLE", total: 2, ladder: true}
	if got := Head(f.rule(), a, seen); got.Line != "" || len(got.Add) != 0 || !got.Return {
		t.Errorf("ladder stepped up: Head = %+v, want a return with no line or record", got)
	}
	f = headsTestFake{mergeable: "MERGEABLE", runsFail: true}
	if got := Head(f.rule(), a, seen); got.Line != "" || len(got.Add) != 0 || got.Return {
		t.Errorf("check runs unread: Head = %+v, want nothing", got)
	}
}

// If the bare watch (no heads) says opened lines, the lead's watch takes the line a conductor waits on.
func TestHeadBareWatchSaysNoOpened(t *testing.T) {
	f := headsTestFake{mergeable: "MERGEABLE", total: 1, pending: 1}
	r := f.rule()
	r.Scoped = false
	if got := Head(r, HeadPR{Repo: "o/svc", Number: 1, Sha: headsTestSha, Branch: "story/a", Age: 30}, nil); got.Return || len(got.Add) != 0 {
		t.Errorf("bare watch: Head = %+v, want nothing", got)
	}
}
