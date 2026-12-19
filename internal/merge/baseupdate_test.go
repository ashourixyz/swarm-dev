package merge

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The wants are bash's: merge_base_update and base_union_try as bin/lib/merge.sh had them, run with
// the real json, within and short_shas, on a stub gh with these answers, a base_union that prints the
// resolver's why (or its `union: <sha> <file>...` line) and exits its code, a record_event that prints
// `record: <outcome>`, and the binary's `_ci-gate merged` (the PR shows the harness and its output).
// The new head's answers are basecheck_test.go's: GitHub's merge of main, bcN, into bcH. Each case's
// lines are its stdout and records in order, then "ok <new head> <BASE_RESOLVED or false>" or
// "refused: <merge_fail's text>"; its calls are the gh calls but the head's reads, which it counts.

// buR is the head a resolver made.
var buR = strings.Repeat("f", 40)

// buURL is the PR every case updates.
const buURL = "https://github.com/o/r/pull/7"

// buPut is the update-branch request, pinned to bcH.
var buPut = "api -X PUT -f expected_head_sha=" + bcH + " repos/o/r/pulls/7/update-branch"

// buView is a read of the PR's head.
const buView = "pr view 7 --repo o/r --json headRefOid"

// buUnion stands for the resolver's call in the calls.
const buUnion = "union"

// The words the refusals share, as bash words them for bcH, main and one commit.
const (
	buWhy   = "the base main moved past aaaaaaa's CI (1 commits it lacks)"
	buFix   = "merge origin/main in, push, and merge the new head"
	buMoved = "base merged: " + buURL + " is now bbbbbbb (aaaaaaa with main merged in); waiting up to 60s for its CI"
	buC422  = "gh: merge conflict between base and head (HTTP 422)\n"
	buStale = "gh: expected head sha didn't match current head ref. (HTTP 422)\n"
	buNoPR  = "gh: could not resolve to a PullRequest\n"
)

// buAgain ends each refusal that merge's next run may not meet.
var buAgain = "merge brings main in itself, with no merge-in from the builder: run merge --head " + bcH + " " + buURL + " again"

// buChecks is NewHeadCheck's calls on bcN, GitHub's merge.
var buChecks = []string{
	"api repos/o/r/commits/" + bcN, "api repos/o/r/branches/main",
	"api repos/o/r/compare/" + bcH + "..." + bcN, "api repos/o/r/compare/" + bcH + "..." + bcS, "api repos/o/r/compare/" + bcS + "..." + bcH,
}

// baseupdateHost is the stub gh: the request fails with putErr as its stderr when putFails, and hangs
// until its context ends with hang. The n-th read of the head gives heads[n], else head, and fails
// with headFails. Every other call is the inner basecheckHost's. It logs each call but the reads, which
// it counts, and counts the calls whose context has no deadline, or one further off than wait.
type baseupdateHost struct {
	inner            *basecheckHost
	putErr           string
	putFails, hang   bool
	head             string
	heads            map[int]string
	headFails        bool
	wait             time.Duration
	calls            []string
	views, unbounded int
}

func (h *baseupdateHost) Run(ctx context.Context, args ...string) iface.GhResult {
	if at, ok := ctx.Deadline(); !ok || time.Until(at) > h.wait {
		h.unbounded++
	}
	call := strings.Join(args, " ")
	switch {
	case call == buView:
		h.views++
		if h.headFails {
			return failed(1, buNoPR)
		}
		head, ok := h.heads[h.views]
		if !ok {
			head = h.head
		}
		return answered(`{"headRefOid": "` + head + `"}` + "\n")
	case call == buPut && h.hang:
		h.calls = append(h.calls, call)
		<-ctx.Done()
		return iface.GhResult{Exit: -1, CutShort: true}
	case call == buPut:
		h.calls = append(h.calls, call)
		if h.putFails {
			return failed(1, h.putErr)
		}
		return answered(`{"message":"Updating pull request branch."}` + "\n")
	}
	h.calls = append(h.calls, call)
	return h.inner.Run(ctx, args...)
}

// buResolved is a resolver's answer.
type buResolved struct {
	head  string
	files []string
	why   string
	ok    bool
}

// If BaseUpdate sent the head merge's resolver made through the new-head checks, recorded base-resolved
// after base-merged, dropped the pull-first words for a head that holds GitHub's merge, or read the
// head one time too few or too many, a case's lines, calls or reads would differ from bash's: each
// goes red. Every gh call must run under a deadline no further off than the wait, and every sleep is
// the read wait, one between each two reads after a yes.
func TestBaseUpdateIsBashs(t *testing.T) {
	refusesConflict := "refused: " + buWhy + ", and GitHub cannot merge it in, a conflict (HTTP 422: merge conflict between base and head), which only the builder can resolve: "
	for _, c := range []struct {
		name            string
		put             string // the request's stderr; it answers when ""
		hang, headFails bool
		head            string // bcH when ""
		heads           map[int]string
		resolve         buResolved
		merged          bool
		edit            func(map[string]string)
		wait            time.Duration // 5 s when 0
		want            []string
		views, sleeps   int
		calls           []string
	}{
		{name: "accepted on the first read", heads: map[int]string{1: bcN},
			want:  []string{"record: base-merged " + bcN + " from " + bcH, buMoved, "ok " + bcN + " false"},
			views: 1, calls: append([]string{buPut}, buChecks...)},
		{name: "accepted on the last read", heads: map[int]string{20: bcN},
			want:  []string{"record: base-merged " + bcN + " from " + bcH, buMoved, "ok " + bcN + " false"},
			views: 20, sleeps: 19, calls: append([]string{buPut}, buChecks...)},
		{name: "a 422 resolved", put: buC422,
			resolve: buResolved{head: buR, files: []string{"docs/port/a.tsv", "tests/speed_list.txt"}, ok: true},
			want: []string{
				"record: base-resolved " + buR,
				"record: base-merged " + buR + " from " + bcH,
				"resolved: " + buURL + "'s conflict with main was only in docs/port/a.tsv, tests/speed_list.txt, where both sides only added lines: merge kept both sides (ours, then theirs) in fffffff, a signed commit it pushed to story/s",
				"base merged: " + buURL + " is now fffffff (aaaaaaa with main merged in); waiting up to 60s for its CI",
				"ok " + buR + " 1",
			},
			views: 1, calls: []string{buPut, buUnion}},
		{name: "a 422 the resolver refuses", put: buC422,
			resolve: buResolved{why: "fetched\nswarm: base-union: bin/x.sh\tis no list file\x01\n"},
			want:    []string{"not resolved: " + buURL + "'s conflict with main: bin/x.sh is no list file", refusesConflict + buFix},
			views:   1, calls: []string{buPut, buUnion}},
		{name: "a 422 the resolver refuses with no why", put: buC422,
			want:  []string{"not resolved: " + buURL + "'s conflict with main: the try said nothing", refusesConflict + buFix},
			views: 1, calls: []string{buPut, buUnion}},
		{name: "a 422 the resolver says ok with no commit", put: buC422,
			resolve: buResolved{head: "nope", files: []string{"docs/port/a.tsv"}, why: "union: nope docs/port/a.tsv", ok: true},
			want:    []string{"not resolved: " + buURL + "'s conflict with main: union: nope docs/port/a.tsv", refusesConflict + buFix},
			views:   1, calls: []string{buPut, buUnion}},
		{name: "the conflict refusal with merged set", put: buC422, merged: true,
			want: []string{"not resolved: " + buURL + "'s conflict with main: the try said nothing",
				refusesConflict + "pull the branch first (it holds GitHub's merge aaaaaaa), then " + buFix},
			views: 1, calls: []string{buPut, buUnion}},
		{name: "a 422 whose re-read fails", put: buC422, headFails: true,
			want:  []string{"refused: " + buWhy + ", and GitHub would not merge it in (HTTP 422: merge conflict between base and head), and gh cannot read the head again to tell a conflict from a branch that moved: " + buAgain},
			views: 1, calls: []string{buPut}},
		{name: "a 422 after a push", put: buStale, head: bcN,
			edit:  func(a map[string]string) { a["commits/"+bcN] = bcCommit(`{"login": "builder"}`, "true", bcH, bcS) },
			want:  []string{"refused: base merge unchecked: " + buURL + "'s head moved from aaaaaaa to bbbbbbb, which GitHub did not make (committer builder, signature verified; GitHub's own merges are web-flow's, verified): review the new head as for any new head"},
			views: 1, calls: []string{buPut, "api repos/o/r/commits/" + bcN}},
		{name: "a 422 after GitHub's merge for another merge", put: buStale, head: bcN,
			want:  []string{"record: base-merged " + bcN + " from " + bcH, buMoved, "ok " + bcN + " false"},
			views: 1, calls: append([]string{buPut}, buChecks...)},
		{name: "a failed request", put: "gh: HTTP 502\n",
			want:  []string{"refused: " + buWhy + ", and asking GitHub to merge it in failed (HTTP 502): " + buAgain},
			calls: []string{buPut}},
		{name: "a failed request with no error", put: "\n",
			want:  []string{"refused: " + buWhy + ", and asking GitHub to merge it in failed (no error given): " + buAgain},
			calls: []string{buPut}},
		{name: "no answer in time", hang: true, wait: time.Second,
			want:  []string{"refused: " + buWhy + ", and GitHub did not answer the request to merge it in within 1s (it may yet push its merge, a head to review): " + buAgain},
			calls: []string{buPut}},
		{name: "a head that never moves",
			want:  []string{"refused: " + buWhy + "; GitHub took the request to merge it in, but its head was still aaaaaaa after 20 reads 0.01 s apart (it may yet push its merge, a head to review): " + buAgain},
			views: 20, sleeps: 19, calls: []string{buPut}},
		{name: "a head gh never reads", headFails: true,
			want:  []string{"refused: " + buWhy + "; GitHub took the request to merge it in, but gh could not read its head after 20 reads 0.01 s apart (it may yet push its merge, a head to review): " + buAgain},
			views: 20, sleeps: 19, calls: []string{buPut}},
		{name: "a head read as empty", heads: map[int]string{1: ""},
			want:  []string{"refused: " + buWhy + "; GitHub took the request to merge it in, but its head was still aaaaaaa after 20 reads 0.01 s apart (it may yet push its merge, a head to review): " + buAgain},
			views: 1, calls: []string{buPut}},
	} {
		t.Run(c.name, func(t *testing.T) {
			answers := bcAnswers()
			if c.edit != nil {
				c.edit(answers)
			}
			wait := cmp.Or(c.wait, 5*time.Second)
			host := &baseupdateHost{inner: &basecheckHost{answers: answers, wait: wait}, putErr: c.put, putFails: c.put != "",
				hang: c.hang, head: cmp.Or(c.head, bcH), heads: c.heads, headFails: c.headFails, wait: wait}
			var out strings.Builder
			var sleeps []time.Duration
			const readWait = 10 * time.Millisecond
			d := Deps{Host: host, Context: t.Context(), Stdout: &out, Sleep: func(w time.Duration) { sleeps = append(sleeps, w) }}
			a := BaseUpdateArgs{Repo: "o/r", N: "7", URL: buURL, Head: bcH, Base: "main", Branch: "story/s", Behind: 1,
				Merged: c.merged, CISeconds: "60", Wait: wait, ReadWait: readWait,
				Resolve: func() (string, []string, string, bool) {
					host.calls = append(host.calls, buUnion)
					return c.resolve.head, c.resolve.files, c.resolve.why, c.resolve.ok
				},
				Record: func(outcome string) { out.WriteString("record: " + outcome + "\n") },
			}
			head, resolved, err := BaseUpdate(d, a)
			end := "ok " + head + " false"
			if resolved {
				end = "ok " + head + " 1"
			}
			if err != nil {
				end = "refused: " + err.Error()
			}
			got := append(strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n"), end)
			if out.Len() == 0 {
				got = got[1:]
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("lines:\n got %q\nwant %q", got, c.want)
			}
			if !slices.Equal(host.calls, c.calls) || host.views != c.views {
				t.Errorf("calls:\n got %q and %d reads of the head\nwant %q and %d", host.calls, host.views, c.calls, c.views)
			}
			if len(sleeps) != c.sleeps || slices.ContainsFunc(sleeps, func(w time.Duration) bool { return w != readWait }) {
				t.Errorf("sleeps %v, want %s of %s", sleeps, strconv.Itoa(c.sleeps), readWait)
			}
			if host.unbounded+host.inner.unbounded != 0 {
				t.Errorf("%d calls with no deadline within %s", host.unbounded+host.inner.unbounded, wait)
			}
		})
	}
}
