package merge

// Run is merge_pr (bin/lib/merge.sh): swarm.sh merge's steps in their order on each route, a story PR's,
// --board's, --release's and --lead's, with its one refusal path (merge_fail). Every step is a func of
// RunSteps, which the binary's merge (cmd/swarm/merge.go) fills from this package's Go. The order is a rule: a
// check moved after the merge is a check lost.

import (
	"context"
	"strings"
)

// The routes, as RunSteps.Parse gives them: the story route is the empty one.
const (
	runBoard   = "--board"
	runRelease = "--release"
)

// The settings Run reads: merge (agent or human) and merge_admin (on or off).
const (
	runAgent   = "agent"
	runHuman   = "human"
	runAdminOn = "on"
)

// runQueueYes is ci_gate queue's answer for a base with a merge queue.
const runQueueYes = "yes"

// runCommand is the command whose events.tsv line a refusal records, runHold starts its hold field and
// runDie its die line.
const (
	runCommand = "merge"
	runHold    = "hold="
	runDie     = "merge: "
)

// runRefused is a refusal's exit, as die exits.
const runRefused = 1

// runMethodsError starts ci_gate's error line, which a methods refusal drops.
const runMethodsError = "error "

// RunSteps are merge_pr's steps, each the Go of one or more of its calls, called in its order and only
// on the routes and settings it calls them on. A refusal comes back as a plain string, empty to go on.
// A step that may hold gives a hold kind beside it (money, protected, dropped-lines or review), which
// the refusal's line carries as hold=<kind>, and the target the line goes under, "" for Run's own. A
// landed line is merge_landed's: the PR merged while this run waited, and the run ends through Landed.
// Each ci_gate mode gives what it printed, its trailing newline dropped, and its exit. The PR's facts
// the steps share (its number, head, file count, head branch, the story's epic, the files read) live in
// the switch's closures; Run holds only what its order and its own refusals need.
type RunSteps struct {
	Merge      string // the merge setting: agent or human (CFG_merge)
	MergeAdmin string // merge_admin: on runs ci_gate admin in place of the queue read (CFG_merge_admin)

	// Asked says whether the arguments Parse read name an --asked-file, so Run calls it after Parse only.
	// nil is a run with none.
	Asked func() bool

	// Record is record_event: the command, the target, the outcome, then each key=value field.
	Record func(command, target, outcome string, fields ...string)
	// ReleaseClaim lets go of the claim Start made (merge_release). It takes no context, so it runs
	// after a stop too.
	ReleaseClaim func()
	// FreeLock frees merge's lock when this run holds it, and does nothing when it holds none: the
	// branches take it, free it and take it again (the rounds, a requeue), and may return with it held
	// (a release keeps it to its merge), as bash sets and clears its EXIT trap with each take and free.
	// It takes no context, so it runs after a stop too.
	FreeLock func()

	// Parse reads merge's arguments (RouteParse): the route ("" for a story PR, --board, --lead or
	// --release), the PR's URL and owner/repo, the target a refusal records under (the URL, or - for
	// none), and why they do not parse.
	Parse func(args []string) (route, url, repo, target, refusal string)
	// Start is the front after the parse (RouteStart): merge_caller, the claim, the PR read and the pin.
	// claimed says this run holds the PR's claim, which a refusal then releases, its own included.
	Start func(ctx context.Context) (claimed bool, head, base, refusal string)
	// MoneyHold is merge_hold, under merge = agent here and under human after the grant.
	MoneyHold func(ctx context.Context) (target, refusal, hold string)
	// Item is the route's own check (RouteItem): the story route's item in review, lead_pr on --lead,
	// the own-repo checks on --board and --release. Its target is the one merge's lines go under from
	// now, even beside its refusal (an item listing the PR that is not in review).
	Item func(ctx context.Context) (target, refusal string)
	// ReleaseCheck is release_check, on --release.
	ReleaseCheck func(ctx context.Context) string
	// CostsNote is costs_note: merge_hold's lifted costs: line, printed and recorded.
	CostsNote func(ctx context.Context)
	// PullForward is the story route's pull-forward for a head an earlier run made by merging the base.
	PullForward func(ctx context.Context)
	// HeadCheck is head_green: whether the head's checks are all green.
	HeadCheck func(ctx context.Context) string
	// AskedPlugin is AskedPluginWhy on the PR's files, on an --asked-file run alone: such a run never
	// merges a version bump, whatever merge_protected says.
	AskedPlugin func(ctx context.Context) string
	// StoryFiles is story_files, on the story route and --lead, with the protected hold under agent.
	StoryFiles func(ctx context.Context) (target, refusal, hold string)
	// EpicGuard is epic_guard, on every route but --release. Its file list is its own, gone when it
	// returns: bash removes it in merge_fail only because merge_fail exits from inside the guard.
	EpicGuard func(ctx context.Context) string
	// DroppedHold is dropped_hold, on every route but --release.
	DroppedHold func(ctx context.Context) (target, refusal, hold string)
	// Grant is merge_grant then grant_protected, under merge = human on every route but --release.
	Grant func(ctx context.Context) (target, refusal, hold string)
	// BoardCosts is the costs check on --board, --lead and an --asked-file run, whose PR may be a board
	// one: a diff that changes a costs: line.
	BoardCosts func(ctx context.Context) (target, refusal, hold string)
	// Methods is ci_gate methods: the repo's merge method, or none.
	Methods func(ctx context.Context) (out string, code int)
	// AdminCheck is ci_gate admin with the method, under merge_admin = on.
	AdminCheck func(ctx context.Context, method string) (out string, code int)
	// QueueRead is ci_gate queue, under merge_admin off: yes for a base with a merge queue.
	QueueRead func(ctx context.Context) (out string, code int)
	// BoardReady is board_ready --review, on --board: what is ready before the merge.
	BoardReady func(ctx context.Context)
	// MinorNote is minor_note, on the story route.
	MinorNote func(ctx context.Context)
	// PortUnlisted is port_unlisted, on the story route.
	PortUnlisted func(ctx context.Context) (target, refusal, hold string)
	// Draft is _pr-ready --merge on the head and URL (cmd/swarm/pr_ready.go's merge form): ok, or what
	// it printed as it failed.
	Draft func(ctx context.Context) (out string, ok bool)

	// Queue is the queue branch, for a base with a merge queue (QueueEnqueue): its look, the lock, the
	// red-base step, the release's checks, the enqueue and its wait. oid is the commit CI on the base is
	// read at, "" for none; stop, not 0 when ci_gate pushed failed and set -e ends merge, its exit.
	Queue func(ctx context.Context) (oid, landed, refusal, hold string, stop int)
	// Direct is the direct branch with the method (DirectMerge): the lock, the route's checks under it
	// (the rounds and the red-base step among them), gh pr merge and the read back. oid is the merge
	// commit.
	Direct func(ctx context.Context, method string) (oid, landed, refusal, hold string)

	// Landed is merge_landed (AfterLanded): the merged-elsewhere end, after Run has freed the lock. It
	// gives the run's exit and its die line, "" for none.
	Landed func(ctx context.Context, line string) (code int, die string)
	// Wait is CI on the base at oid (AfterWait): its verdict, ci_gate main's exit and line, and stop,
	// not 0 when a step stopped merge as set -e stops bash: its exit, with nothing after it run.
	Wait func(ctx context.Context, route, oid string, queued bool) (rc int, why string, stop int)
	// StoryTail is the story route's end after the wait (AfterStory), given its verdict: ciOK and ""
	// when there was no wait.
	StoryTail func(ctx context.Context, oid string, rc int, why string) (code int, die string)
	// RouteTail is --board's, --release's and --lead's end after the wait (AfterRouteTail): the line
	// merge dies with, "" when it exits 0.
	RouteTail func(ctx context.Context, route, oid string, rc int, why string) (die string)
}

// runResult is what a step gives Run: why it refuses (empty to go on), its hold kind, the target its
// refusal records under when the step names one, a merged-elsewhere line, and a stop's exit, not 0 when
// merge ends there saying nothing, as set -e ends bash.
type runResult struct {
	target, why, hold, landed string
	stop                      int
}

// runStep is one of Run's steps.
type runStep func(ctx context.Context) runResult

// runState is one run: what Run holds between its steps.
type runState struct {
	s                  RunSteps
	route, url, repo   string
	target, head, base string
	method, oid        string
	claimed, branched  bool
	queued             bool
}

// Run runs merge's steps on args in merge_pr's order and gives the run's exit and its die line, "" for
// none. The first step that refuses ends the run on refuse's path; a merged-elsewhere line ends it
// through Landed; a stop ends it with its exit and the lock freed, as bash's EXIT trap frees it;
// otherwise the wait for CI on the base and its route's tail end it.
func Run(ctx context.Context, args []string, s RunSteps) (code int, die string) {
	r := &runState{s: s}
	var why string
	r.route, r.url, r.repo, r.target, why = s.Parse(args)
	if why != "" {
		return r.refuse(runResult{why: why})
	}
	switch res := r.each(ctx, r.steps()); {
	case res.why != "":
		return r.refuse(res)
	case res.landed != "":
		return r.land(ctx, res.landed)
	case res.stop != 0:
		r.s.FreeLock()
		return res.stop, ""
	}
	return r.end(ctx)
}

// each runs steps in order up to the first that refuses, gives a landed line or stops, and gives its
// result.
func (r *runState) each(ctx context.Context, steps []runStep) runResult {
	for _, step := range steps {
		if res := step(ctx); res.why != "" || res.landed != "" || res.stop != 0 {
			return res
		}
	}
	return runResult{}
}

// steps are merge_pr's steps after the parse up to the method read, each on the routes and settings
// bash runs it on, and on an --asked-file run, which bash never had, AskedPlugin and BoardCosts too.
func (r *runState) steps() []runStep {
	s, route := r.s, r.route
	asked := s.Asked != nil && s.Asked()
	var out []runStep
	add := func(on bool, f runStep) {
		if on {
			out = append(out, f)
		}
	}
	add(true, r.start)
	add(s.Merge == runAgent, runHeld(s.MoneyHold))
	add(true, r.item)
	add(route != "" && route != LeadFlag && route != runBoard, runWhy(s.ReleaseCheck))
	add(true, runNote(s.CostsNote))
	add(route == "", runNote(s.PullForward))
	add(true, runWhy(s.HeadCheck))
	add(asked, runWhy(s.AskedPlugin))
	add(route == "" || route == LeadFlag, runHeld(s.StoryFiles))
	add(route != runRelease, runWhy(s.EpicGuard))
	add(route != runRelease, runHeld(s.DroppedHold))
	add(s.Merge == runHuman && route != runRelease, runHeld(s.Grant))
	add(s.Merge == runHuman && route != runRelease, runHeld(s.MoneyHold))
	add(route == runBoard || route == LeadFlag || asked, runHeld(s.BoardCosts))
	return append(out, r.finalSteps()...)
}

// finalSteps are merge_pr's steps from the method read on: the method, the admin check or the queue
// read, the notes, the draft check, then the queue or direct branch.
func (r *runState) finalSteps() []runStep {
	s, route := r.s, r.route
	out := []runStep{r.methods}
	if s.MergeAdmin == runAdminOn {
		out = append(out, r.admin)
	} else {
		out = append(out, r.queueRead)
	}
	if route == runBoard {
		out = append(out, runNote(s.BoardReady))
	}
	if route == "" {
		out = append(out, runNote(s.MinorNote), runHeld(s.PortUnlisted))
	}
	return append(out, r.draft, r.branch)
}

// branch is the queue branch when the base has a merge queue, the direct branch otherwise. From here a
// branch may hold merge's lock, so every end of the run frees it (FreeLock).
func (r *runState) branch(ctx context.Context) runResult {
	r.branched = true
	if r.queued {
		oid, landed, why, hold, stop := r.s.Queue(ctx)
		r.oid = oid
		return runResult{why: why, hold: hold, landed: landed, stop: stop}
	}
	oid, landed, why, hold := r.s.Direct(ctx, r.method)
	r.oid = oid
	return runResult{why: why, hold: hold, landed: landed}
}

// refuse is merge_fail, the one refusal path: it records `merge <target> <why>`, with hold=<kind> when
// the step gave one, frees merge's lock once a branch may hold it, lets go of the claim and dies
// `merge: <why>`.
func (r *runState) refuse(res runResult) (int, string) {
	target := r.target
	if res.target != "" {
		target = res.target
	}
	var fields []string
	if res.hold != "" {
		fields = []string{runHold + res.hold}
	}
	r.s.Record(runCommand, target, res.why, fields...)
	if r.branched {
		r.s.FreeLock()
	}
	if r.claimed {
		r.s.ReleaseClaim()
	}
	return runRefused, runDie + res.why
}

// land ends a run whose PR merged elsewhere, the lock freed first, as merge_landed's callers free it.
func (r *runState) land(ctx context.Context, line string) (int, string) {
	if r.branched {
		r.s.FreeLock()
	}
	return r.s.Landed(ctx, line)
}

// end frees the lock the branch may have kept (a release's, which it holds to its merge), waits for CI
// on the base when the merge gave a commit, and ends on the route's tail, unless the wait stopped merge.
func (r *runState) end(ctx context.Context) (int, string) {
	r.s.FreeLock()
	rc, why, stop := ciOK, "", 0
	if r.oid != "" {
		rc, why, stop = r.s.Wait(ctx, r.route, r.oid, r.queued)
	}
	switch {
	case stop != 0:
		return stop, ""
	case r.route == "":
		return r.s.StoryTail(ctx, r.oid, rc, why)
	}
	if die := r.s.RouteTail(ctx, r.route, r.oid, rc, why); die != "" {
		return runRefused, die
	}
	return 0, ""
}

func (r *runState) start(ctx context.Context) runResult {
	claimed, head, base, why := r.s.Start(ctx)
	r.claimed, r.head, r.base = claimed, head, base
	return runResult{why: why}
}

func (r *runState) item(ctx context.Context) runResult {
	target, why := r.s.Item(ctx)
	if target != "" {
		r.target = target
	}
	return runResult{why: why}
}

// methods is the method read's three refusals: every try failed on the network, any other failure,
// and a repo that allows no method.
func (r *runState) methods(ctx context.Context) runResult {
	out, code := r.s.Methods(ctx)
	pre := "gh cannot read " + r.repo + "'s merge methods: "
	switch {
	case code == methodsNetFailed:
		return runResult{why: pre + out + "; run swarm.sh merge again"}
	case code != 0:
		return runResult{why: pre + strings.TrimPrefix(out, runMethodsError)}
	case out == "":
		return runResult{why: r.repo + " allows no merge method"}
	}
	r.method = out
	return runResult{}
}

func (r *runState) admin(ctx context.Context) runResult {
	if out, code := r.s.AdminCheck(ctx, r.method); code != 0 {
		return runResult{why: "--admin may not merge " + cutRunes(r.head, shortSHA) + " into " + r.base + ": " + out}
	}
	return runResult{}
}

func (r *runState) queueRead(ctx context.Context) runResult {
	out, code := r.s.QueueRead(ctx)
	if code != 0 {
		return runResult{why: "could not read whether " + r.base + " has a merge queue: " + out}
	}
	r.queued = out == runQueueYes
	return runResult{}
}

// draft refuses with _pr-ready's line, or says it said nothing.
func (r *runState) draft(ctx context.Context) runResult {
	out, ok := r.s.Draft(ctx)
	if ok {
		return runResult{}
	}
	if out == "" {
		out = "_pr-ready failed on " + r.url + ", so whether it is a draft is unknown"
	}
	return runResult{why: out}
}

// runWhy is a step that may refuse.
func runWhy(f func(context.Context) string) runStep {
	return func(ctx context.Context) runResult { return runResult{why: f(ctx)} }
}

// runHeld is a step that may refuse with a hold, under a target of its own.
func runHeld(f func(context.Context) (string, string, string)) runStep {
	return func(ctx context.Context) runResult {
		target, why, hold := f(ctx)
		return runResult{target: target, why: why, hold: hold}
	}
}

// runNote is a step that never refuses.
func runNote(f func(context.Context)) runStep {
	return func(ctx context.Context) runResult {
		f(ctx)
		return runResult{}
	}
}
