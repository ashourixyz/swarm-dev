---
kind: code
status: blocked
epic: v041-fixes-speed
risk: high
fix: true
depends_on: []
needs: the epics this one waits on (): this epic is planned ahead of them, so every story waits until they land
touches: [internal/merge/queue_main.go, internal/merge/queue_main_test.go, internal/merge/testdata/queue_main/, cmd/swarm/cigate.go:queue-main form, cmd/swarm/cigate_test.go:queue-main cases]
estimate_lines: 280
easy: false
---

# Go that nothing runs yet: whether the merge queue's run on main's commit covers CI on main, and what is left to wait for

After a queued merge, swarm.sh merge waits for CI on main's merge commit (`ci_gate main`, bin/lib/merge.sh:1875), a second full run of what the queue just ran on the same commit: about 5 minutes a merge on 2026-12-07. New file internal/merge/queue_main.go, with no caller: merge-queue-main-ci wires it. QueueMain(inputs) gives covered, wait(paths) or full. Inputs, from GitHub's real shapes: the merge_group workflow runs whose head_sha is the sha (`actions/runs?head_sha=<sha>&event=merge_group`); the sha's check runs, tied to a workflow run by check_suite.id (a REST check run has no event field); the required checks with their apps (is_req's rule, internal/merge/mainpoll.go); and the workflows a push of this commit should start (expected, internal/merge/expected.go, from #1540). It is full (wait as today) when any of these holds: the required list is empty or unread; the sha is the head_sha of no merge_group run; a required check has no completed success check run in a merge_group run's suite; a required check comes from an app with no workflow run; or any finished check run of a required check on the sha, a push run included, is red. Otherwise each expected push workflow that also ran in the merge group, green, on this sha is covered. The rest are push-only (in this repo release.yml and scorecard.yml, which run on push alone). With none left it is covered; with some left it is wait(paths): only those workflows' push runs are waited for. Form `_ci-gate queue-main <repo> <sha> <base> <changed> <seconds> <poll>` in cmd/swarm/cigate.go reads these through the code host under a deadline. On wait(paths) it polls only those paths' push runs until all finish or the seconds pass. It prints `ok queue <sha7>` with exit 0 when covered and every left run is green, and `full <why>` with exit 5 otherwise (red, missing, timed out, or not covered), so the caller then waits as today. internal/merge is protected: the user merges it.

**Done when:**
- (1) go test ./internal/merge/ passes with QueueMain cases on recorded real-shaped JSON: covered (every required check green in the merge group, no push-only workflow); wait(release.yml) when release.yml is expected; full on an empty required list, an unread one, a sha with only push runs, a required check missing, a required check from an app with no workflow run, and a required check's push run on the sha already red. (2) go test ./cmd/swarm/ passes with the form: with a push-only run pending then green it prints ok after polling only that run (the gh stub logs no read of the covered workflows' runs); with it red, missing or past the seconds it prints full and exits 5. (3) go test -v ./internal/layers/ passes. Each case fails when its part is removed, proved on a worktree copy without .git (AGENTS.md).
