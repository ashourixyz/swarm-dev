package main

// dropped_hold.go holds the reads of merge's hold on a PR whose own merges of the base dropped base
// lines (#693), which internal/merge's DroppedHold, the one copy of the hold's decision, runs in-process.

import (
	"context"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
)

// The outcome's record line: droppedHoldNoNote when the item in review records nothing, else
// droppedHoldNote and then the record, which, empty, drops the record.
const ()

// droppedHoldList is jq over the PR's commits: each one's SHA and its count of parents.
const droppedHoldList = `.[] | "\(.sha) \(.parents | length)"`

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
