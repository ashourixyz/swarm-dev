---
kind: code
status: blocked
epic: port-board-pr
risk: high
fix: true
depends_on: [readers-exit, board-pr-tests-outside]
needs: the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [bin/lib/lifecycle.sh:board_pr, tests/board_pr_test.sh:split critic cases, scripts/allow/stage-3/split-critic-seconds.md, docs/reference-lead.md:swarm.sh board-pr entry]
estimate_lines: 80
easy: true
---

# Fix: board-pr open's split critic counts as newer only in a later whole second, on every bash

Needs no story. fix: true, a behaviour change on purpose. board_pr's open refuses a split whose .swarm/<epic>/split-critic.json is not newer than the worktree's .git, with bash's -nt. macOS's bash 3.2 compares whole seconds, and bash 5.1 and later (CI's) compare nanoseconds, so a critic written in the second the worktree started passes on one and is refused on the other. The Go port cannot keep both. One policy on every bash: newer means a later whole second of mtime, as bash 3.2 reads it and as done's critic rule already reads it (int(getmtime) against the tip's commit time). The test becomes perl's integer stat of the two files compared, keeping -nt's rule that a missing second file counts as older. board-pr-bounds edits board_pr after this. docs/reference-lead.md's swarm.sh board-pr entry gains one line: the critic counts as newer only in a later whole second. fx_board_pr_split's same-second case changes from passed to refused on CI's bash, so the PR adds scripts/allow/stage-3/split-critic-seconds.md (P14) naming that case's exact lines; scripts/allow/README.md gives the format, and --draft prints the hunks. The PR names board-pr-checks-go as the story that ports this check.

From the plan PR's codex pass: it needs fx_board_pr_split, which board-pr-tests-outside adds, to show its changed output and record the allow-list hunks, so it waits on that story.

**Done when:**
- (1) tests/board_pr_test.sh gains three split cases: a critic with .git's exact mtime (refused), one later in the same second (refused), and one a second later (passes), each mtime set with perl's Time::HiRes::utime. (2) It passes on CI and in a local make test whose PATH puts macOS's /bin/bash first; the PR quotes both. (3) tests/diff_run.sh --base origin/main HEAD differs only in fx_board_pr_split's same-second lines, which the allow entry names, and is clean with the entry applied. (4) On a worktree copy without .git, board_pr_test.sh goes red under bash 5.1 or later with the check put back to -nt (the PR names the bash), and with >= in place of >; the PR quotes the FAIL lines. (5) shellcheck, make check and scripts/select-tests.sh --run pass.
