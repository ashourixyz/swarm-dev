---
kind: code
status: blocked
epic: port-status
risk: high
fix: true
depends_on: [foundation-exit, port-lead-queue-agents]
needs: the epics this one waits on (foundation-exit, port-lead-queue-agents): this epic is planned ahead of them, so every story waits until they land
touches: [bin/lib/merge.sh:REF_READ_WAIT, bin/lib/merge.sh:ref_in and fetch_branch, tests/retire_fixes_ancestry_test.sh:bound cases]
estimate_lines: 90
easy: false
---

# fetch_branch and ref_in bound each git read outside a report

Needs no story. fix: true, a change on purpose: outside status, fetch_branch's fetch and ls-remote and ref_in's merge-base have no time bound (bin/lib/merge.sh:4452-4464). So a hung origin or git holds merge --release (release_base :3650, release_moved, release_parent :3690) and fix-main (fix_ancestry :2530, fix_superseded :2562) for good. The port needs a bound, since iface.Repo takes only a positive one (internal/iface/iface.go:62-70). This story adds it in the bash first, so refs-go and refs-switch change nothing. It is a fix to bash not yet ported, kept small (AGENTS.md); refs-switch picks it up. New REF_READ_WAIT=60 in merge.sh's top block: how long one git read of fetch_branch or ref_in may take. No SWARM_ override: a test that sources merge.sh sets the variable. ref_in runs merge-base under `within "${REF_READ_WAIT}"` always. Under status it ran unbounded until now, since status_reads passes merge-base to command git (:4720-4722). A read cut there gives 2, as any status over 1 does. fetch_branch, with no report running (REPORT_END unset; once next-switch has merged, status is the one bash report), runs fetch and then ls-remote each under `within "${REF_READ_WAIT}"`, stdin from /dev/null. A fetch cut at the bound still asks ls-remote, as any failed fetch does, so the wait is at most twice the bound. Under a report it runs as today, through status's git wrapper, where the report's deadline bounds both reads and names each cut one. No fixture's output changes, so no allow entry (P14). risk high: release_base and release_parent run in merge --release, and fix_ancestry in fix-main.

**Done when:**
- (1) New checks in tests/retire_fixes_ancestry_test.sh's harness, with REF_READ_WAIT=1 set after merge.sh is sourced and a git first on PATH that runs the real git but execs a 37 s sleep for fetch, ls-remote or merge-base: fix_ancestry still prints 1 and returns within 4 s (two bounds and slack); fix_superseded retires nothing when merge-base hangs, as ref_in gives 2. (2) tests/stacked_status_test.sh passes, so status's reads keep the report's deadline and names. (3) On a worktree copy without .git, check (1) goes red with fetch_branch's within dropped, and with ref_in's. The PR quotes the FAIL lines. (4) tests/retire_fixes_ancestry_test.sh, merge_release_queue_test.sh, shellcheck and scripts/select-tests.sh --run pass.
