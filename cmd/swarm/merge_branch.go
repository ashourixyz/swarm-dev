package main

// merge_branch.go is merge's two branches over their internal/merge Go: the merge queue's
// (QueueEnqueue) and the direct merge (DirectMerge) with its base rounds (Rounds), with the lock
// (TakeMergeLock), the looks from a wait (Waiter), the red-base step (RedBase) and the release check
// again on a moved base.

import (
	"context"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/fixmain"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/release"
	"github.com/redscaresu/swarm-dev/internal/reportwindow"
)

// mergeBranchLook is the lock's looks every MERGE_POLL seconds: a whole number above 0, else each second.
var mergeBranchLook = regexp.MustCompile(`^[1-9][0-9]*$`)

// queueBranch is the queue branch (QueueEnqueue). A signal after the last check before the enqueue
// is held for the queue's wait, which stops the PR on it (signalsMerge's Hold). The hold ends once
// the wait has dequeued the PR: the requeue's reads (its first step reads the board's paths) and its
// lock wait run unheld, as queue_flake's ran with queue_merge's traps gone, so a signal there frees
// the lock and ends merge; its enqueue is held again. The resolve of a conflict and the wait for its
// head's CI run unheld too, as auto-merge is off by then. Each gh runs in a process group of its own, so a
// terminal's Ctrl-C reaches merge alone and cuts neither the enqueue nor the call that stops the PR.
func (m *mergeRun) queueBranch(ctx context.Context) (oid, landed, refusal, hold string, stop int) {
	d := m.gateDeps(ctx)
	d.Host = waitGithubHost(m.c, gh.Host{Group: true})
	out := merge.QueueEnqueue(d, merge.QueueEnqueueIn{Repo: m.a.Repo, N: m.a.N, Head: m.head, Base: m.pr.Base, URL: m.a.URL,
		Target: m.target, Only: m.a.Only, Upgrade: m.a.Upgrade, CISeconds: m.ciSeconds, Poll: m.poll, ReadWait: m.readWait},
		m.queueSteps(ctx, d))
	m.catch.Hold(false)
	m.queue = out
	return out.Oid, out.Landed, out.Refusal, out.Hold, out.Exit
}

// queueSteps are the queue branch's steps under ctx, ci_gate's reads through d. A take, the resolve of a
// conflict and the requeue's first step end the hold; a take on --board or --lead, a red-base step that
// passes and a release's empty queue each start it, as the enqueue comes next.
func (m *mergeRun) queueSteps(ctx context.Context, d merge.Deps) merge.QueueEnqueueSteps {
	only := m.a.Only
	hold := func() { m.catch.Hold(true) }
	return merge.QueueEnqueueSteps{
		Look: func(clock bool) string { return m.look(ctx, !clock) },
		Take: func(string, string) (string, string, string, string) {
			m.catch.Hold(false)
			t := m.take(ctx, "")
			if t.Path != "" && only != "" && only != merge.RouteRelease {
				hold()
			}
			return t.Path, t.Left, t.Landed, t.Refusal
		},
		Free: m.free,
		RedBase: func(string, string) string {
			why := m.redBase(ctx)
			if why == "" {
				hold()
			}
			return why
		},
		Moved: func(_, _, head, _ string) string { return m.releaseCheck(true, head) },
		QueueEmpty: func(repo, base, pr, command string) error {
			err := release.Deps{Host: waitGithubHost(m.c, mergeHost)}.QueueEmpty(repo, base, pr, command)
			if err == nil {
				hold()
			}
			return err
		},
		MergedState: func(pr, repo string) (string, string) {
			return merge.MergedState(d, pr, repo, mergeSeconds(m.readWait))
		},
		Resolve: func(head string) (string, bool) {
			m.catch.Hold(false)
			next, ok := merge.BaseResolve(m.baseUpdateDeps(ctx), m.baseUpdateArgs(ctx, head))
			if ok {
				m.head = next
			}
			return next, ok
		},
		Rounds: m.roundSteps(ctx),
		BoardPaths: func() string {
			m.catch.Hold(false)
			paths, _ := m.c.frame.boardPaths()
			return strings.Join(paths, "\n")
		},
		Record: func(command, target, outcome string) { m.record(command, target, outcome) },
	}
}

// direct is the direct branch (DirectMerge) with the method: the lock, the route's checks under it,
// gh pr merge and the read back.
func (m *mergeRun) direct(ctx context.Context, method string) (oid, landed, refusal, hold string) {
	d := m.gateDeps(ctx)
	r := merge.DirectMerge(d, merge.DirectSteps{
		Lock: func() (string, string, string) {
			t := m.take(ctx, "")
			return t.Path, t.Landed, t.Refusal
		},
		Free:         m.free,
		ReleaseMoved: func() string { return m.releaseCheck(true, m.head) },
		BaseMoved:    func() (string, string) { return m.baseMoved(ctx, m.head, false) },
		Rounds: func(head, lock string) merge.DirectRounds {
			o := merge.Rounds(merge.RoundArgs{Head: head, Base: m.pr.Base, URL: m.a.URL, Lock: lock}, m.roundSteps(ctx))
			m.head = o.Head
			return merge.DirectRounds{Head: o.Head, Lock: o.Lock, Landed: o.LandedLine, BaseLanded: o.Landed, Why: o.Refusal, Hold: o.Hold}
		},
		AdminCheck: func(head string) (string, bool) {
			out, code := m.gate(ctx, "admin", m.a.Repo, m.pr.Base, head, method)
			return out, code == 0
		},
		RedBase: func() string { return m.redBase(ctx) },
		Record:  m.recordFields,
	}, merge.DirectArgs{Route: m.a.Only, Target: m.target, URL: m.a.URL, Repo: m.a.Repo, PR: m.a.N, Base: m.pr.Base, Head: m.head,
		Method: method, Admin: m.c.frame.setting(mergeAdminKey) == "on", ReadWait: mergeSeconds(m.readWait)})
	return r.Merge, r.Landed, r.Why, r.Hold
}

// take is merge_lock <repo> <base> [<then>] (TakeMergeLock), the lock holding this process's pid, its
// looks merge_look's; a lock taken is the one the run holds.
func (m *mergeRun) take(ctx context.Context, then string) merge.MergeLockTake {
	poll := 0
	if v := mergeOr(os.Getenv(mergePollVar), strconv.Itoa(mergePoll)); mergeBranchLook.MatchString(v) {
		poll, _ = strconv.Atoi(v)
	}
	t := merge.TakeMergeLock(merge.Deps{Store: m.c.store, Now: clock.Real, Sleep: clock.Sleep, Stdout: m.c.stdout, Stderr: m.c.stderr}, merge.MergeLockOpts{
		Project: m.c.frame.project, Repo: m.a.Repo, Base: m.pr.Base, Pid: m.pid,
		Wait: mergeWhole(mergeLockWaitVar, merge.MergeLockWait), Pidless: mergeWhole(mergeLockPidless, merge.MergeLockPidless),
		Poll: poll, URL: m.a.URL, Look: func() (string, error) { return m.look(ctx, true), nil },
	}, then)
	if t.Path != "" {
		m.holdLock(t.Path)
	}
	return t
}

// look is merge_look: with read, the PR read once and the clock; without, the clock alone.
func (m *mergeRun) look(ctx context.Context, read bool) string {
	since := int64(-1)
	if s, err := strconv.ParseInt(m.since, 10, 64); err == nil {
		since = s
	}
	n, _ := strconv.Atoi(m.a.N)
	return m.wait.WaiterCheck(ctx, merge.WaiterPR{Repo: m.a.Repo, N: n, Pid: m.pid}, since, read)
}

// redBase is red_base on the PR's repo and base, for a story PR (RedBase): its refusal, or "".
func (m *mergeRun) redBase(ctx context.Context) string {
	return mergeBranchRedBase(ctx, m.c, waitGithubHost(m.c, netReadHost), merge.RedBaseIn{Repo: m.a.Repo, Base: m.pr.Base, Target: m.target, Item: m.item})
}

// mergeBranchRedBase is RedBase on in's repo, base and story over c's board and events.tsv, which it
// fills in; watch's base-green line asks it too (watch.go's baseShut). Each read runs as the _net-read
// entry runs it (NetRead over netReadTry), through host under ctx, its naps scaled; one whose nap cannot
// be scaled exits 1 with that error on stderr, as the entry's die did.
func mergeBranchRedBase(ctx context.Context, c *call, host iface.CodeHost, in merge.RedBaseIn) string {
	in.Board, in.Events, in.Key = c.frame.board, c.frame.eventsLog, fixmain.MainKey(in.Repo, in.Base)
	return merge.RedBase(in, merge.RedBaseReads{
		KeyReds: fixReadsLog(c).KeyReds,
		IsFile: func(path string) bool {
			fi, err := c.store.Stat(path)
			return err == nil && fi.Mode().IsRegular()
		},
		Read: func(o merge.NetReadOpts, form string, args ...string) merge.NetTry {
			o.Nap = clock.Nap
			got, err := merge.NetRead(ctx, o, netReadTry(c, host, form, args))
			if err != nil {
				return merge.NetTry{Stderr: "_net-read: " + err.Error() + "\n", Code: 1}
			}
			return got
		},
		CIData: fixmain.CIData, RedNamesOnly: fixmain.RedNamesOnly, Stderr: c.stderr,
	})
}

// roundSteps are the base rounds' steps (Rounds), each over its Go under ctx.
func (m *mergeRun) roundSteps(ctx context.Context) merge.RoundSteps {
	return merge.RoundSteps{
		Merged:     func(head string) bool { return m.board.BaseMerged(m.target, head) },
		MergedFrom: func(head string) string { return m.board.BaseMergedFrom(m.target, head) },
		Moved:      func(head string, merged bool) (string, string) { return m.baseMoved(ctx, head, merged) },
		Update: func(head, behind string, merged bool) (string, bool, string) {
			return m.baseUpdate(ctx, head, behind, merged)
		},
		PullForward: func(old, next string) { m.pullForward(ctx, old, next) },
		Clock:       func() string { return m.look(ctx, false) },
		CI:          func(old, head, left string) (bool, string, string) { return m.baseCI(ctx, old, head, left) },
		PRNow: func(head string) (bool, string) {
			return merge.BasePRNow(ctx, waitGithubHost(m.c, baseCIPRNowHost), merge.BasePRNowCall{Repo: m.a.Repo, N: m.a.N, Head: head, Base: m.pr.Base,
				URL: m.a.URL, Wait: mergeSeconds(m.movedWait)})
		},
		Dropped: func(head string) (string, string) { return m.droppedHold(ctx, head) },
		Take: func(then string) (string, string, string) {
			t := m.take(ctx, then)
			return t.Path, t.Landed, t.Refusal
		},
		Free: m.free,
	}
}

// baseMoved is base_moved <repo> <head> <base> <pr> [<merged>] (BaseMoved): the commits head lacks,
// "" with none, or the refusal.
func (m *mergeRun) baseMoved(ctx context.Context, head string, merged bool) (string, string) {
	paths, _ := m.c.frame.boardPaths()
	gate := m.gateDeps(ctx)
	gate.Host = waitGithubHost(m.c, baseMovedHost)
	return merge.BaseMoved(merge.BaseMovedCall{Repo: m.a.Repo, Head: head, Base: m.pr.Base, Board: strings.Join(paths, "\n"),
		Wait: mergeSeconds(m.movedWait), Limit: m.movedWait, ReadWait: m.readWait, Project: m.c.frame.project, Merged: merged},
		merge.BaseMovedReads{Gate: gate, Origin: merge.OriginReads{Repo: originRepo(ctx), Host: gate.Host}, Stop: ctx})
}

// baseUpdate is merge_base_update (BaseUpdate, Union as its resolver): its lines printed as they
// come, then the new head and whether merge's Union made it, or the refusal.
func (m *mergeRun) baseUpdate(ctx context.Context, head, behind string, merged bool) (string, bool, string) {
	args := m.baseUpdateArgs(ctx, head)
	args.Behind, _ = strconv.Atoi(behind)
	args.Merged = merged
	next, resolved, err := merge.BaseUpdate(m.baseUpdateDeps(ctx), args)
	if err != nil {
		return "", false, err.Error()
	}
	return next, resolved, ""
}

// baseUpdateDeps is ci_gate's Deps over ctx, with the host the base merge's reads go through.
func (m *mergeRun) baseUpdateDeps(ctx context.Context) merge.Deps {
	d := m.gateDeps(ctx)
	d.Host = waitGithubHost(m.c, baseUpdateHost)
	return d
}

// baseUpdateArgs is the merge of the PR's base into head, with Union as its resolver.
func (m *mergeRun) baseUpdateArgs(ctx context.Context, head string) merge.BaseUpdateArgs {
	c := m.c
	spec := mergeFetchWait()
	fetch, _ := reportwindow.Bound(spec, clock.Real())
	brief, _ := c.frame.projectBrief()
	trailers := briefTrailersText(c, brief)
	return merge.BaseUpdateArgs{Repo: m.a.Repo, N: m.a.N, URL: m.a.URL, Head: head, Base: m.pr.Base, Branch: m.branch,
		CISeconds: m.ciSeconds, Wait: mergeSeconds(m.movedWait), ReadWait: mergeSeconds(m.readWait),
		Record: func(outcome string) { m.record(mergeName, m.target, outcome) },
		Resolve: func() (string, []string, string, bool) {
			got, err := merge.Union(baseUnionDeps(c, prFetchRepo, waitGithubHost(c, baseUpdateHost), ctx), merge.UnionArgs{Repo: m.a.Repo, N: m.a.N,
				Head: head, Base: m.pr.Base, Branch: m.branch, ID: strconv.Itoa(m.pid), FetchWait: fetch, FetchSpec: spec,
				Moved: mergeWhole(mergeMovedWaitVar, 60), Trailers: trailers})
			if err != nil {
				return "", nil, err.Error(), false
			}
			return got.Commit, got.Files, "", true
		}}
}

// baseCI is base_ci <old> <head> (BaseCI): wait-pr --head <head> in process, under merge's catch,
// with WAIT_PR_FRESH and MERGE_CI_GRACE, its lines on stdout as they come, cut at left seconds when
// that is shorter than wait-pr's own limit. wait-pr reads by REST when GraphQL refuses it, so its
// hosts are not waitGithubHost's.
func (m *mergeRun) baseCI(ctx context.Context, old, head, left string) (bool, string, string) {
	c := m.c
	w := merge.BaseCIWait{Repo: m.a.Repo, N: m.a.N, Old: old, New: head, Base: m.pr.Base}
	env := func(key string) string {
		switch key {
		case waitPrFresh:
			return "1"
		case baseCIGrace:
			return m.grace
		}
		return os.Getenv(key)
	}
	out := &baseCIOut{to: c.stdout}
	wc := *c
	wc.args, wc.stdout, wc.stderr = baseCIWaitArgs(w, left, env), out, out
	wc.kept = nil
	catch := func(context.Context, func(), func(int)) (context.Context, func()) { return ctx, func() {} }
	w.Exit = waitPrRun(&wc, env, catch, func(int) {})
	w.Out = out.kept.String()
	cause, refusal := merge.BaseCI(w)
	return cause == "", cause, refusal
}
