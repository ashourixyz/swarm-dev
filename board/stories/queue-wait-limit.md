---
kind: code
status: ready
fix: true
loop: true
depends_on: []
touches: [bin/lib/merge.sh:MERGE_CI_SECONDS, bin/lib/merge.sh:merge_queued's _ci-gate queued call, internal/merge/queued.go:wait, docs/reference-merging.md:§ Merge queue]
estimate_lines: 60
easy: false
---

# swarm.sh merge leaves a queued PR in the merge queue while its checks still run

Once a PR's merge group starts, `swarm.sh merge` gives its CI `MERGE_CI_SECONDS` (1800 s), then turns auto-merge off and takes the PR out of the queue itself.
With GitHub's runners backed up, a group's checks wait longer than that to start, so a PR with no red check is taken out and has to be queued again.
Each removal also makes the queue rebuild the groups behind it, which adds runs to the same backlog.

`.swarm/events.tsv` for 2026-12-19 has 47 `unconfirmed (timeout (in the merge queue))` lines.
GitHub's own `checks_timed_out` shows once in the queue history of the nine PRs read (#2435 to #2466); almost every other removal there reads `manual`, which is this one.
#2462 was queued at 11:18:02 and taken out at 11:48:26, with five of its six workflows green and CI still queued for a runner.
`SWARM_MERGE_WAIT_LIMIT` does not help, as it sets only the whole wait's limit.

The queue has its own limit for this, the ruleset's `check_response_timeout_minutes`, and GitHub drops the PR at it with `checks_timed_out`.
So merge needs no shorter one: while a group's checks are queued or running, let GitHub end the wait, and keep the whole wait's limit (`WaitLimit`) as the backstop.
Raise the whole wait's default too if a group can outlast it.
`MERGE_CI_SECONDS` stays as it is for CI on the base after a merge, and for a head merge merged the base into.

**Done when:**
- A test whose group's checks stay queued past `MERGE_CI_SECONDS` and then pass shows the PR merged, with no `dequeuePullRequest` or `disablePullRequestAutoMerge` call. With the fix reverted it goes red, and the PR quotes the FAIL line.
- A test shows a PR GitHub drops with `checks_timed_out` still ends as `dequeued (checks_timed_out)`, and one shows the whole wait's limit still takes the PR out.
- docs/reference-merging.md § Merge queue says which limit ends the wait.
- gofmt -l . prints nothing; go vet ./..., go test ./..., shellcheck and scripts/select-tests.sh --run pass.
