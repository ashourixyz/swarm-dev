---
kind: code
status: blocked
epic: v041-fixes-speed
risk: high
fix: true
depends_on: [drive-entry-go, ]
needs: drive-entry-go: the `_drive tick` entry and its DRIVE_NEED exit, which wait_lead calls once a poll.; the epics this one waits on (): this epic is planned ahead of them, so every story waits until they land
touches: [bin/lib/lifecycle.sh:wait_lead drive call, tests/wait_lead_drive_test.sh, docs/reference-lead.md:wait --lead drive lines, docs/reference-lead.md:lead_stop off and /loop sentence, docs/reference-logs.md:drive event, README.md:lead_stop lever, AGENTS.md:lead_stop lever, scripts/test-map.tsv:tests/wait_lead_drive_test.sh row]
estimate_lines: 150
easy: false
---

# wait --lead runs the drive's tick on each poll with one binary call, so the lead needs no loop

Needs drive-entry-go: the `_drive tick` entry and its DRIVE_NEED exit, which this calls. https://github.com/ashourixyz/swarm-dev/issues/1530 and https://github.com/ashourixyz/swarm-dev/issues/1524. wait_lead (bin/lib/lifecycle.sh:6032) gains one call per poll: `binary_run _drive tick` with `--load-held` when `( load_hold drive ) 2>/dev/null` fails. The call is in a subshell with its stderr dropped, so load_hold's die never ends the lead's wait. It prints the entry's output, and returns as it does for its other lines when the exit is DRIVE_NEED. Nothing else is bash: the timer, lock, forms and need lines are the entry's. wait_lead's lead_lock (:5985) already keeps one wait --lead per project. A takeover leaves the old tick's holder to finish or die, and the entry's lock covers both cases. Docs, each its own item: docs/reference-lead.md's wait --lead entry lists the `drive:` and `need:` lines and the `drive <form>` event; docs/reference-logs.md lists the event. The docs that say a lead is driven by /loop change with it: README.md's and AGENTS.md's lead_stop lever and docs/reference-lead.md:937 say the drive does the mechanical steps a /loop did. The PR names lw-switch as the story that moves this call into Go with the rest of wait --lead. The PR body says Closes #1524 when next-uncollected-line shows merged on gh, else Refs #1524. The PR body says Closes #1530 when the other two #1530 stories (reconcile-combined and drive-review-pass) show merged on gh, else Refs #1530. A PR that says Closes posts one comment on https://github.com/ashourixyz/swarm-dev/issues/1530 saying that step 7 (close superseded do-not-merge PRs) is left out by the user's call of 2026-12-08, and quotes that comment's URL in its body. risk high: it closes conductors and runs tidy --yes unattended. cmd/swarm gains files from many stories of this epic at once: name every helper after its file, so two siblings never redeclare a name in the merge queue.

**Done when:**
- (1) New tests/wait_lead_drive_test.sh with stubs (the binary's `_drive tick` stub logs its calls and arguments): wait --lead calls it once a poll; with load_hold failing it passes --load-held and the wait does not end; a DRIVE_NEED exit makes wait --lead return with the need line; a 0 exit with drive: lines does not. (2) Across several polls in that test, reconcile and unblock run only from the entry, never from wait_lead's bash. (3) tests/doc_check_test.sh passes, and README.md, AGENTS.md and docs/reference-lead.md no longer say the lead needs a /loop. (4) The PR body follows the #1530 and #1524 rules in the scope. Each case fails when its part is removed, proved on a worktree copy without .git (AGENTS.md).
