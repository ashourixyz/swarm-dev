---
status: active
agreed: 2026-12-08
depends_on: []
---

# v0.41.0: the retro fixes, open issues and the lead's lessons land in Go, the swarm tidies itself, and CI and the Stop hooks run faster

**Agreed:** the user agreed this epic up front on 2026-12-08 ("can I agree to your epics up front"), before going to sleep. Its plan's open calls go under **Decided by the lead**, for the user to overrule in the morning.

Everything this epic changes in the swarm lands in Go (AGENTS.md's Go-first rule): a fix to code not yet ported goes into the Go package that ports it, or into a new binary entry, never into more bash or Python. A story names the port story that later deletes the bash it bypasses.

**Done when:**
- **Retro fixes in Go.** close-pane-gone, watch-merged-line and next-front-of-board are rescoped to land in Go and are built. codex-pane-no-prompt (https://github.com/ashourixyz/swarm-dev/pull/1509), close-cut-names (https://github.com/ashourixyz/swarm-dev/pull/1480) and plan-slug-fix-main (https://github.com/ashourixyz/swarm-dev/pull/1464), which land in bash, have their logic in Go, called from the bash, with a differential fixture showing the same output. stalls-epic-deps and conductor-wait-idle (with bg-running-binary, which it needs) are built.
- **GitHub issues.** Every open issue at https://github.com/ashourixyz/swarm-dev/issues when the plan is written is either fixed in Go by a story of this epic, or closed with a comment saying why. Each story names its issue, and the issue closes when the story merges.
- **The swarm tidies itself.** A `tidy_minutes` setting (default about 60) has `wait --lead` run the safe part of `swarm.sh tidy` (empty and retired panes, worktrees whose story left the board with nothing to lose) on that timer, after a conductor's report is collected, and after a release; `tidy --board` stays a list for the lead. `swarm.sh optimise` suggests `tidy_minutes` from the repo's own numbers and flags an overdue tidy with `swarm.sh tidy --yes` as its fix.
- **CI is faster.** Measured on the macos-tests runner and the Linux shards before and after, quoted in each PR:
  - `swarm.sh merge` takes the merge queue's green run as CI on main when main's commit is the merge group's commit, so it no longer waits for a second full run (about 5 minutes a merge on 2026-12-07);
  - shellcheck checks only the changed shell files on a PR and all of them in the queue, under 1 minute on a PR (4.6 minutes median on 2026-12-07);
  - diff-run's fixtures are split across parallel jobs, as the test shards are, under 3 minutes (4.6 to 5.3);
  - macos-tests under 3 minutes (5.1), for example by caching the Go build.
- **The Stop hooks are faster.** `agent-state.sh idle` and `lead-stop.sh` together stay under a budget the plan sets from a measurement on this Mac, wall time and process starts, both in tests/speed_list.txt. agent-state's idle path and lead-stop's decision run in Go (lead-stop reads only what it decides on, not all of `next`); port-hooks' hook-state-switch and hook-stop-switch build on them.

- **The lead's memories become the swarm's own behaviour.** Each lesson the lead keeps in its memory notes today lands in the swarm, in Go, so the note can go:
  - Local test runs on a slow machine: `scripts/select-tests.sh --run` and `make test` time a few process starts first; when they are slow (the threshold from a measurement on this Mac), they say so, and run the mapped files through `make test-docker` when Docker is there, or raise `TEST_FILE_TIMEOUT` and print which files CI must gate.
  - A stacked build's parent: the builder's brief and `swarm.sh` keep a builder from merging its parent's story branch unless a Stacked line or nudge says to, and after the parent merges, the restack nudge (https://github.com/ashourixyz/swarm-dev/pull/1334) also names the merge of `origin/main` and the `go build ./... && go vet ./...` step before the push.
  - Sibling stories in one Go package: when two stories that may build at once add files to the same Go package, the conductor or builder is told so, and a check before the push (`go build ./...` over the branch merged with each open sibling PR of that package, or with main once a sibling landed) catches a redeclared name before the merge queue does.
  - An allow entry's PR number: `scripts/allow/stage-<n>/<slug>.md` no longer needs the PR number before the PR exists; diff-run reads the PR from the branch (`story/<slug>`), so `pr:` may be left out, and two entries never share one.
  - Codex and the web: `swarm.sh doctor` reports codex's provider and whether `codex_web` can search on it, so the facts in the lead's codex note are read from the machine.
  - The lead's routine calls: commands/swarm.md says the lead makes the routine calls (restarts, reviews, conductors, load) and logs each with `swarm.sh intervene`, and next-front-of-board makes `next` name a conductorless epic, so the lead never idles on a quiet board.
  Each item's PR says which memory note it retires, and the lead deletes the note once it merges.
- **The swarm drives itself; the lead needs no loop** (https://github.com/ashourixyz/swarm-dev/issues/1530, https://github.com/ashourixyz/swarm-dev/issues/1524). `swarm.sh wait --lead` gains a drive timer, in Go, with one copy running at a time and new work held while load is over `max_load`. On each tick it runs reconcile and unblock and does the mechanical steps a lead's `/loop` does today: collect every conductor that has reported, from the local report files with no herdr read (so a cut read never misses one, #1524); wake a conductor idle behind a leftover swarm.sh wait by sending its note (conductor-wait-idle makes that reach it); finish an epic stalls-epic-deps finds empty; record a review pass that `review` held once the head is unchanged; and run the safe tidy (the tidy timer above lives here, not in a second loop). It prints one line per thing it did and one per thing that needs a person (an owner's decision, a security finding, a design change, an agent it cannot wake). It never merges, releases or edits code, and leaves `kind: lead` stories to the lead. Separately, reconcile does not reopen a story whose PR was closed with a `combined into #<n>` comment. #1530 and #1524 close when these merge.

**Out of scope:** new features beyond these, and the stage-2 and stage-3 port epics, which carry on beside this one.

**Your part:** none before the build; the user reads **Decided by the lead** after the plan lands.
