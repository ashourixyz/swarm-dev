---
kind: lead
status: blocked
epic: flakes
depends_on: [herdr-cut-reap, watch-opened-polls]
needs: herdr-cut-reap and watch-opened-polls: their fixes on main, whose record this story reads
---

# Read CI's record for the four flakes fixed before this epic, and agree it meets the Done when

Four of the six flakes were found and fixed by merged PRs before this epic: tests/diff_run_test.sh (https://github.com/ashourixyz/swarm-dev/pull/1944), tests/watch_cache_test.sh (https://github.com/ashourixyz/swarm-dev/pull/1119), tests/upgrade_detached_test.sh (https://github.com/ashourixyz/swarm-dev/pull/1662 and https://github.com/ashourixyz/swarm-dev/pull/1669) and TestPollLoopStaysQuiet (https://github.com/ashourixyz/swarm-dev/pull/2028).
Each fixing PR names its cause and carries a proof that the test can fail.
Removing a timing fix reproduces the flake only under load, which this machine must not run, so no new red proof is made here.

The lead runs a read-only sweep of CI's record since each fix: every attempt of every run from 1 through `run_attempt`, counting only attempts that reached the test, and a log it cannot read as unknown, not green.
For TestPollLoopStaysQuiet, macOS's merge-queue and main runs since https://github.com/ashourixyz/swarm-dev/pull/2028; the sweep waits until the record holds about 300 of them, or states the odds of the smaller window.
It also reads main's record for fx_swarms_cut and watch_opened_test.sh after herdr-cut-reap and watch-opened-polls merge.

**Done when:**
- A comment on this epic's last PR, or the finish PR, lists for each of the six: the cause and the PR that names it, the proof that the test can fail, and the attempts read since its fix with how many were red.
- **You:** agree that this record meets the epic's Done when for the four flakes fixed before it (the PR's cause and can-fail proof, plus CI's record since in place of new repeat runs), or say which needs more.
