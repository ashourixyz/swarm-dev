package main

// dropped_hold.go is the _dropped-hold entry: bash's dropped_hold (bin/lib/merge.sh), merge's hold on a
// PR whose own merges of the base dropped base lines (#693), runs it in one binary_run line and passes
// what it prints to protected_note and merge_fail, so internal/merge's DroppedHold is the one copy of
// the hold's decision.

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
)

// How many arguments the entry takes: <owner/repo> <n> <head> <base> <url> <wait>, then <slug> on the
// story route.
const (
	droppedHoldArgs      = 6
	droppedHoldStoryArgs = 7
)

// droppedHoldUsage starts the line a run with the wrong arguments dies with.
const droppedHoldUsage = "_dropped-hold takes <owner/repo> <n> <head> <base> <url> <wait> [<slug>]," +
	" <owner/repo> and <base> as a PR URL and a branch name hold them, <n> digits, <head> a full 40-character SHA" +
	" and <wait> a whole number of seconds"

// The outcome's record line: droppedHoldNoNote when the item in review records nothing, else
// droppedHoldNote and then the record, which, empty, drops the record.
const (
	droppedHoldNoNote = "-"
	droppedHoldNote   = "="
)

// droppedHoldList is jq over the PR's commits: each one's SHA and its count of parents.
const droppedHoldList = `.[] | "\(.sha) \(.parents | length)"`

// droppedHoldKinds are the outcome's first line, by kind.
var droppedHoldKinds = map[merge.DroppedHoldKind]string{
	merge.DroppedHoldPass: "pass", merge.DroppedHoldHeld: "held", merge.DroppedHoldUnchecked: "unchecked", merge.DroppedHoldRefuse: "refuse",
}

func init() {
	register("_dropped-hold", entry{needsFrame: true, run: func(c *call) int { return droppedHoldEntry(c, prFetchRepo, prFetchHost) }})
}

// droppedHoldEntry is `_dropped-hold <owner/repo> <n> <head> <base> <url> <wait> [<slug>]`: merge.DroppedHold
// for the PR, each read within <wait> seconds (BASE_MOVED_WAIT): gh's list of its commits through
// merge.NetRead, gh pr view's head, and the dropped-lines command in-process (droppedCmdDeps and
// droppedCmdOpts, its fetch within the command's own wait), given --story <slug> with a <slug>. It
// prints the outcome on three lines and exits 0: pass, held, unchecked or refuse; the record line
// (droppedHoldNoNote, or droppedHoldNote and the record); then the hold's what, the unchecked hold's why
// or the refusal, empty for a pass. Each line break in the last two is a space. A wrong argument exits 1
// with one line on stderr and nothing on stdout. A TERM, HUP or INT kills git's and gh's groups, deletes
// the refs, prints nothing and exits 128 plus its number (refsStopped).
func droppedHoldEntry(c *call, repo func(context.Context) iface.Repo, host iface.CodeHost) int {
	a := c.args
	if len(a) != droppedHoldArgs && len(a) != droppedHoldStoryArgs {
		return c.die(1, droppedHoldUsage+", and was given "+refsGiven(a))
	}
	into := a[3] // outcome-scan: ok the entry's own <base> argument, no file
	wait, err := strconv.Atoi(a[5])
	if err != nil || !mergesOnlyRepo.MatchString(a[0]) || !prFetchNumber(a[1]) || !fullSHA(a[2]) || !mergesOnlyBase.MatchString(into) {
		return c.die(1, droppedHoldUsage+", and was given "+refsGiven(a))
	}
	pr := merge.DroppedHoldPR{Repo: a[0], N: a[1], Head: a[2], Base: into, URL: a[4], Wait: a[5]} // outcome-scan: ok the entry's own <url> argument, no file
	if len(a) == droppedHoldStoryArgs {
		pr.Story = a[6]
	}
	return refsStopped(func(stop context.Context) int {
		d, o := droppedCmdDeps(c, repo, host, stop), droppedCmdOpts(c, wait)
		got := merge.DroppedHold(pr, merge.DroppedHoldReads{
			Commits: func() (string, int) { return droppedHoldCommits(stop, host, pr, wait) },
			Head:    func() string { return droppedHoldHead(stop, host, pr, wait) },
			Check: func(args []string) merge.DroppedHoldRun {
				res := merge.DroppedCmd(d, o, args)
				out, errs := droppedCmdText(res)
				return merge.DroppedHoldRun{Stdout: out, Stderr: errs, Exit: res.Code}
			},
		})
		if stop.Err() != nil {
			return 1 // refsStopped gives the signal's code; bash, stopped too, reads nothing
		}
		rec := droppedHoldNoNote
		if got.Note {
			rec = droppedHoldNote + droppedBreaks.Replace(got.Record)
		}
		if _, err := fmt.Fprintf(c.stdout, "%s\n%s\n%s\n", droppedHoldKinds[got.Kind], rec, droppedBreaks.Replace(got.Text)); err != nil {
			return 1
		}
		return 0
	})
}

// droppedHoldCommits is gh's list of the PR's commits, `<sha> <parent count>` a line, as gh_answer gave
// merge_gh's: every page, through NetRead within wait, any failure on the network tried again. It gives
// stdout alone with exit 0, else stdout and then stderr, with the exit (merge.NetCut for one its wait
// cut, merge.NetFailed when every try failed on the network).
func droppedHoldCommits(stop context.Context, host iface.CodeHost, pr merge.DroppedHoldPR, wait int) (string, int) {
	got, err := merge.NetRead(stop, merge.NetReadOpts{Seconds: wait, AnyCode: true, Nap: clock.Nap}, func(ctx context.Context) merge.NetTry {
		return netReadGh(host.Run(ctx, "api", "--paginate", "--jq", droppedHoldList, "repos/"+pr.Repo+"/pulls/"+pr.N+"/commits?per_page=100"))
	})
	switch {
	case err != nil:
		return "cannot nap between the reads: " + err.Error(), 1
	case got.Code == 0:
		return got.Stdout, 0
	}
	return got.Stdout + got.Stderr, got.Code
}

// droppedHoldHead is the head gh pr view reads now, within wait, as `json "d['headRefOid']"` prints it;
// "" when gh fails or is cut short, or its answer is no JSON object with the key.
func droppedHoldHead(stop context.Context, host iface.CodeHost, pr merge.DroppedHoldPR, wait int) string {
	ctx, cancel := context.WithTimeout(stop, time.Duration(max(wait, 1))*time.Second)
	defer cancel()
	r := host.Run(ctx, "pr", "view", pr.N, "--repo", pr.Repo, "--json", "headRefOid")
	if r.Exit != 0 || r.CutShort || r.Signal != 0 || r.NoStart != nil {
		return ""
	}
	v, err := merge.Loads(string(r.Stdout))
	if err != nil {
		return ""
	}
	o, ok := v.(*merge.Object)
	if !ok {
		return ""
	}
	h, ok := o.Get("headRefOid")
	if !ok {
		return ""
	}
	return merge.Str(h)
}
