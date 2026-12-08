---
status: active
agreed: 2026-12-08
depends_on: []
---

# v0.41.0: the retro fixes and open issues land in Go, the swarm tidies itself, and CI and the Stop hooks run faster

**Agreed:** the user agreed this epic up front on 2026-12-08 ("can I agree to your epics up front"), before going to sleep. Its plan's open calls go under **Decided by the lead**, for the user to overrule in the morning.

Everything this epic changes in the swarm lands in Go (AGENTS.md's Go-first rule): a fix to code not yet ported goes into the Go package that ports it, or into a new binary entry, never into more bash or Python. A story names the port story that later deletes the bash it bypasses.

**Done when:**
- **Retro fixes in Go.** close-pane-gone, watch-merged-line and next-front-of-board are rescoped to land in Go and are built. codex-pane-no-prompt (https://github.com/ashourixyz/swarm-dev/pull/1509), close-cut-names (https://github.com/ashourixyz/swarm-dev/pull/1480) and plan-slug-fix-main (https://github.com/ashourixyz/swarm-dev/pull/1464), which landed in bash, have their logic in Go, called from the bash, with a differential fixture showing the same output. stalls-epic-deps and conductor-wait-idle (with bg-running-binary, which it needs) are built.
- **GitHub issues.** Every open issue at https://github.com/ashourixyz/swarm-dev/issues when the plan is written is either fixed in Go by a story of this epic, or closed with a comment saying why. Each story names its issue, and the issue closes when the story merges.
- **The swarm tidies itself.** A `tidy_minutes` setting (default about 60) has `wait --lead` run the safe part of `swarm.sh tidy` (empty and retired panes, worktrees whose story left the board with nothing to lose) on that timer, after a conductor's report is collected, and after a release; `tidy --board` stays a list for the lead. `swarm.sh optimise` suggests `tidy_minutes` from the repo's own numbers and flags an overdue tidy with `swarm.sh tidy --yes` as its fix.
- **CI is faster.** Measured on the macos-tests runner and the Linux shards before and after, quoted in each PR:
  - `swarm.sh merge` takes the merge queue's green run as CI on main when main's commit is the merge group's commit, so it no longer waits for a second full run (about 5 minutes a merge on 2026-12-07);
  - shellcheck checks only the changed shell files on a PR and all of them in the queue, under 1 minute on a PR (4.6 minutes median on 2026-12-07);
  - diff-run's fixtures are split across parallel jobs, as the test shards are, under 3 minutes (4.6 to 5.3);
  - macos-tests under 3 minutes (5.1), for example by caching the Go build.
- **The Stop hooks are faster.** `agent-state.sh idle` and `lead-stop.sh` together stay under a budget the plan sets from a measurement on this Mac, wall time and process starts, both in tests/speed_list.txt. agent-state's idle path and lead-stop's decision run in Go (lead-stop reads only what it decides on, not all of `next`); port-hooks' hook-state-switch and hook-stop-switch build on them.

**Out of scope:** new features beyond these, and the stage-2 and stage-3 port epics, which carry on beside this one.

**Your part:** none before the build; the user reads **Decided by the lead** after the plan lands.
