---
status: active
hld: 2026-12-13-swarm-dev-v0-48-port-by-velocity-operator-merges
depends_on: []
---

# Order stage 3 so the merge path builds first

## Goal

HLD goals 1 to 4 and § 11. Stage 3 builds merge path first, in an order the story graph can hold. A gate holds each port epic until its stories have been read against main. The fix-inside-port rule is written where planners and builders read it. Each of the six reported problems is re-checked on v0.47.2 and gets a carrier story or a closing reason. The draft epic the-lead-hands-work-off goes on the board.

## Done when

**Done when:**
- On origin/main, a walk of every depends_on in board/epics and board/stories finds no cycle. The order PR quotes it.
- Until port-merge leaves the board, no story is `ready` that is outside port-merge's dependency closure, groups 1 to 4 and port-board-pr. The order PR quotes the walk, and the lead runs it again once readers-exit has left.
- The order PR lists each place the order differs from HLD § 1's four groups, and which patch each epic now ships in.
- Each stage-3 and stage-4 epic that holds a blocked port or fix story has a `kind: lead` re-read story in its depends_on. On a copy of the board, unblock readies no such story while its epic's gate is there.
- For each epic of groups 1 to 4, the gate is finished only after its re-read board PR merged. That PR names the commit read, how many stories were kept, dropped and re-scoped, and why each was dropped.
- A walk finds no `ready` story with an open depends_on. Each re-read PR quotes it.
- Every port epic that carries P1 (24 files) holds the new rule, citing this HLD's § 2 by path, in place of P7 and P1's freeze clause. AGENTS.md's fix-in-place sentence states the new rule and its exceptions.
- Every re-scoped port story that carries a fix is `fix: true`, or `port: true` with each tests/ file it changes in `touches`. Each re-read PR quotes the check.
- Each of issues 2032 to 2037 has a comment that says what the re-check on v0.47.2 found. The carrier story it names is on the board, in a named epic, with a Done when line for the fix, or the comment gives the reason the issue closes.
- A port story for the rows `status` reads from bash (merge_rows) is on the board. It names its epic, the patch it ships in and the `awaiting your merge` fix.
- board/epics/the-lead-hands-work-off.md is on main with status: draft, and no story names it.

## Order

Set by order-board (board PR, 2026-12-15). The user's go on its choices is in the v0.48 HLD's § User decisions. Each place the order differs from HLD § 1's four groups:

- port-merge's dependency closure takes all of port-story (26 stories) and port-close (30), through merge-wire-after and conduct-names-go. It takes all 21 of port-board-pr, through merge-onboard-export, 4 of port-review-agent's 20, and 1 of port-conduct's 19 (conduct-names-go). So group 4's port-close and port-story build before or beside group 3, not after it.
- port-board-pr is in none of the four groups, yet port-merge needs all of it. It is gated with group 1 and ships in patch 1.
- port-wait-agent is group 1, but outside port-merge's closure.
- Issue 2032's bash half is in port-story (conduct-stop-rules-go), not port-merge (HLD:237, :504).
- Epic-level `depends_on: port-merge` fits only port-step-up and port-lead-wait. port-conduct takes it at story level, on the 18 stories port-merge does not need; conduct-names-go keeps its list, since merge-wire-after needs it. Epic level on port-conduct, port-review-agent or port-board-pr makes a cycle.

**Patches.** Each stage-3 epic ships in:

| Epic | Patch |
|---|---|
| port-wait-pr | 1 |
| port-agent-starts | 1 |
| port-release | 1 |
| port-wait-agent | 1 |
| port-board-writers | 1 |
| port-board-pr | 1 |
| port-merge-base | 2 |
| port-tell | 2 |
| port-reconcile | 3 |
| port-merge | 3 |
| port-close | 4 |
| port-story | 4 |
| port-review-agent | 4 |
| port-conduct | the Go rewrite HLD's own patches, after group 3 |
| port-step-up | the Go rewrite HLD's own patches, after group 3 |
| port-upgrade | the Go rewrite HLD's own patches, after group 3 |
| port-lead-wait | the Go rewrite HLD's own patches, after group 3 |
| port-guard | the Go rewrite HLD's own patches, after group 3 |
| port-hooks | the Go rewrite HLD's own patches, after group 3 |
| lead-wait-fixes | the Go rewrite HLD's own patches, after group 3 |
| port-frame | stage 4 |
| bash-retired | stage 4 |

**What holds patch 1.** port-board-writers cannot leave the board before port-board-pr does: drop-port and finish-port wait on the port-board-pr epic (board/stories/drop-port.md:7, finish-port.md:7). port-board-pr's pull-switch waits on reconcile-arms (pull-switch.md:7), which waits on close-arms, close-switch and the port-tell epic (reconcile-arms.md:6). port-wait-agent cannot leave before stall-reads-arm (port-step-up) merges: wait-agent-switch and wait-agent-stall-wire wait on it (wait-agent-switch.md:7, wait-agent-stall-wire.md:7), and port-step-up waits on port-merge, by its gate and by its epic line. stages-and-releases names a group's patch only once the group's last epic leaves the board (board/epics/stages-and-releases.md:25). So patch 1 waits for those stories (in this walk port-wait-pr, port-agent-starts and port-release leave by step 5, port-board-pr at 14, port-board-writers at 16 and port-wait-agent at 32, after port-merge at 28). User's go, 2026-12-15: keep this, patch 1 waits; port-board-writers, port-board-pr and port-wait-agent stay in patch 1.

**Gates.** Each gate's depends_on, and the step of order-board's walk (from C4) at which unblock readies it. The six group-1 gates (reread-port-wait-pr, reread-port-agent-starts, reread-port-release, reread-port-wait-agent, reread-port-board-writers, reread-port-board-pr) name fixture-tag-run, stages-and-releases' from-tag story, in place of that epic's slug.

| Gate | depends_on | Readies at step |
|---|---|---|
| reread-port-merge-base | order-board, order-reread-method, order-fix-rule, port-wait-pr | 4 |
| reread-port-close | order-board, order-reread-method, order-fix-rule, port-agent-starts, rate-backoff-entry, red-scan-switch, wait-adapters, watch-arms, writer-frame-fields | 5 |
| reread-port-story | order-board, order-reread-method, order-fix-rule, port-agent-starts, issues-2032-recheck, wait-pr-tests-outside | 5 |
| reread-port-tell | order-board, order-reread-method, order-fix-rule, port-agent-starts, bridge-deadline, rate-backoff-entry, red-scan-reads-go, red-scan-switch, watch-arms | 5 |
| reread-port-reconcile | order-board, order-reread-method, order-fix-rule, port-tell, issues-recheck, base-reads-switch, close-arms, merges-only-switch, overlap-go, state-drop-port | 10 |
| reread-port-conduct | order-board, order-reread-method, order-fix-rule, port-story | 19 |
| reread-port-review-agent | order-board, order-reread-method, order-fix-rule, port-story, issues-recheck | 19 |
| reread-port-merge | order-board, order-reread-method, order-fix-rule, port-merge-base, port-reconcile, port-release, port-wait-pr, issues-recheck, issues-2032-recheck, order-status-rows-port, conduct-names-go, review-pass-go | 25 |
| reread-port-step-up | order-board, order-reread-method, order-fix-rule, port-story, port-close, port-merge, merge-frame-fields | 29 |
| reread-port-lead-wait | order-board, order-reread-method, order-fix-rule, port-wait-agent, port-reconcile, port-merge, codex-stop-go | 33 |
| reread-lead-wait-fixes | order-board, order-reread-method, order-fix-rule, port-lead-wait | 38 |
| reread-port-upgrade | order-board, order-reread-method, order-fix-rule, port-step-up, port-conduct, port-review-agent, port-lead-wait, port-wait-pr | 38 |
| reread-port-guard | order-board, order-reread-method, order-fix-rule, port-merge, port-upgrade | 42 |
| reread-bash-retired | order-board, order-reread-method, order-fix-rule, loop-exit, port-frame | after the walk |
| reread-port-agent-starts | order-board, order-reread-method, order-fix-rule, fixture-tag-run | after the walk |
| reread-port-board-pr | order-board, order-reread-method, order-fix-rule, fixture-tag-run | after the walk |
| reread-port-board-writers | order-board, order-reread-method, order-fix-rule, fixture-tag-run, issues-recheck | after the walk |
| reread-port-frame | order-board, order-reread-method, order-fix-rule, loop-exit | after the walk |
| reread-port-hooks | order-board, order-reread-method, order-fix-rule, port-guard, lead-wait-fixes, port-board-pr, port-board-writers | after the walk |
| reread-port-release | order-board, order-reread-method, order-fix-rule, fixture-tag-run | after the walk |
| reread-port-wait-agent | order-board, order-reread-method, order-fix-rule, fixture-tag-run | after the walk |
| reread-port-wait-pr | order-board, order-reread-method, order-fix-rule, fixture-tag-run, ghrate-budget-read, merge-rate-limit-wait, workflow-file-cache | after the walk |

**Re-checks.** A story of a gated epic that waits, at story level, on a story in another epic that its gate does not reach can merge after the gate readies, so the re-read reads it early. The lead reads it against main again once that upstream merges, and fixes a stale line in a board PR. 40 stories in 12 gates, on this tree (the plan's count at 6f165bf56 was 55 in 11; v0.48.0 work has merged since):

| Gate | Story | Upstream |
|---|---|---|
| reread-bash-retired | retired-binary-home | release-gate-wait |
| reread-port-board-pr | brief-trailers-go | brief-go, story-frame-fields |
| reread-port-board-pr | pull-switch | adapter-group-kill, reconcile-arms |
| reread-port-board-pr | board-pr-switch | writer-frame-fields, story-frame-fields, adapter-group-kill |
| reread-port-board-pr | init-switch | handover-report-go, review-rules-go, adapter-group-kill |
| reread-port-board-pr | init-store-methods | handover-report-go, wait-adapters |
| reread-port-board-writers | writer-frame-fields | frame-start-fields |
| reread-port-board-writers | handover-report-go | wait-adapters |
| reread-port-close | close-frame-fields | story-frame-fields |
| reread-port-close | close-switch | tell-arms, tell-switch |
| reread-port-close | close-idle-wire | tell-arms, bridge-starts |
| reread-port-close | close-arms | tell-arms, tell-switch |
| reread-port-close | close-agent-wire | bridge-starts, tell-arms |
| reread-port-conduct | codex-review-go | review-shared-rules-go |
| reread-port-conduct | conduct-brief-go | merge-frame-fields |
| reread-port-conduct | codex-fallback-go | review-shared-rules-go |
| reread-port-conduct | codex-prompt-go | review-shared-rules-go |
| reread-port-lead-wait | lw-signals-starts | codex-review-go |
| reread-port-reconcile | reconcile-switch | close-switch |
| reread-port-reconcile | review-fixtures | review-gaps-outside |
| reread-port-reconcile | reconcile-arms | close-switch |
| reread-port-reconcile | merge-calls-swap | close-idle-switch |
| reread-port-reconcile | review-mark-go | review-rounds-go |
| reread-port-reconcile | review-switch | close-switch |
| reread-port-reconcile | review-heads-go | review-rounds-go |
| reread-port-release | release-grant-go | handover-report-go |
| reread-port-review-agent | review-handoff-go | review-brief-held-reason |
| reread-port-step-up | restart-go | conduct-brief-go |
| reread-port-step-up | ladder-go | conduct-brief-go |
| reread-port-story | brief-go | brief-push-after-codex |
| reread-port-wait-agent | wait-agent-fixtures | start-fixtures |
| reread-port-wait-agent | wait-agent-form-fixtures | start-fixtures |
| reread-port-wait-agent | wait-agent-pane-wire | agent-field-go |
| reread-port-wait-agent | wait-agent-lead-arm | wait-pr-frame-exit, tell-arms, tell-switch, review-rounds-go |
| reread-port-wait-agent | wait-agent-switch | tell-arms, bridge-starts, deliver-prompt-go, prompt-reads-go, wait-adapters, free-name-go, agent-field-go, start-agent-go, wait-pr-frame-exit, close-frame-fields, tell-switch, close-arms, close-switch, rate-backoff-entry, reconcile-arms, red-scan-switch, review-pass-go, watch-arms, stall-reads-arm |
| reread-port-wait-agent | wait-agent-pane-stop | workspaces-go |
| reread-port-wait-agent | wait-agent-pane-check | agent-field-go, close-fields-go, frame-start-fields |
| reread-port-wait-agent | wait-agent-rules-go | close-fields-go |
| reread-port-wait-agent | wait-agent-stall-wire | tell-switch, stall-reads-arm |
| reread-port-wait-agent | wait-agent-runner | runner-calls-go |

**Lead chain.** Through depends_on, 18 lead stories run in series: order-exit-hold, order-board, stage2-exit, reread-port-tell, reread-port-reconcile, reread-port-review-agent, reread-port-merge, reread-port-step-up, reread-port-lead-wait, reread-port-upgrade, reread-port-guard, pg-live-check, reread-port-hooks, hook-live-checks, stage3-exit, reread-port-frame, reread-bash-retired, stage4-exit. That is past plan-epic's 3-deep cap (commands/plan-epic.md:99, :109), an exception the user agreed on 2026-12-15: the depth is the port order the Go rewrite HLD already set, and a gate per epic reads each story just before it builds.


## Out of scope

- Building any port: the port epics stay under the Go rewrite HLD and build under their own conductors.
- Changing an epic's `hld:` line, or which commands stage 3 ports.
- Re-reading an epic outside groups 1 to 4 inside this epic: its gate holds it, and the lead re-reads it when it nears.
- A new setting for the order of epics.
- Building the draft epic the-lead-hands-work-off.

## Constraints

- Nothing in stage 3 starts until the lead finishes stage2-exit (kind: lead, status: blocked, board/stories/stage2-exit.md:2-3) and readers-exit leaves the board. Every port epic waits on readers-exit (line 4 of each board/epics/port-*.md).
- The order lives in board files only. A conductor starts for an active epic that has a ready story (internal/next/front.go:222-232, :271-293). No code changes.
- The gate is a story slug in an epic's depends_on. A slug is open while its story file is (internal/unblockscan/unblockscan.go:285-306), and `next` already prints a line for a ready lead story that holds an epic (commands/swarm.md:92). The plan proves it on a copy of the board first.
- Gates of groups 1 to 4 are this epic's stories. A gate for any other epic names no epic of this HLD, so this epic leaves the board once group 4 is re-read.
- Epic-level `depends_on: port-merge` fits only port-step-up and port-lead-wait. port-conduct takes it at story level, on the stories port-merge does not need. port-board-pr builds before port-merge (contradictions 1 and 2).
- P7 is a literal line in 7 epic files (board/epics/port-merge.md:69 is one). P1's freeze clause is in 24 (board/epics/port-merge.md:63). The Go rewrite HLD still states the old rule (board/hld/2026-11-18-swarm-dev-v0-32-go-rewrite.md:320, :352-353).
- A port story that carries a fix lists the fix's test file in `touches`, or the patch gate refuses the patch (internal/release/nonfix_rules.go:94-97, :198-205). It also adds scripts/allow/stage-3/<slug>.md.
- Carriers, as the code has them. Issue 2034: merge-refuse-red-base (port-merge). Issue 2036's drop: drop-port (port-board-writers), whose Done when asserts `a plain story refused` (board/stories/drop-port.md:16). Issue 2036's `repo:` line: mainfix-go or red-log-go (port-reconcile). Issue 2035: state-drop-port (port-board-writers), contradiction 5. reconcile's crash on a rate-limited read: port-reconcile. `swarm.sh review`'s merge_costs note: review-mark-go (port-reconcile). merge's `no HLD grants merge for it` line on a protected PR (bin/lib/merge.sh:378): merge-protected-go (port-merge). Issue 2037's refusal: review-next-go (port-review-agent). Issue 2032: lead-loop has the Go half (contradiction 6).
- In-place fixes name the port story that picks them up: net-read-go (port-merge-base), upg-hold-go (port-upgrade), brief-go and conduct-stop-rules-go (port-story), review-shared-rules-go (port-review-agent).
- The order PR lists each clash between a port story and a file a v0.48.0 epic changes. Known ones: internal/merge/pollcache.go, internal/prqueue/review.go, tests/diff_run.sh, hooks/lead-session.sh. That epic's plan adds the story depends_on, and the port story is re-read after the v0.48.0 story merges.
- Group 1's gates also wait on stages-and-releases' from-tag run (the fixture-tag-run story), so no port fixture merges before it.
- Carve-out (HLD:473): a port story the re-read changes is listed again. On the go, one with an open depends_on returns to `blocked`, never `ready`: a conductor asks only for `ready` (internal/next/front.go:280-289).
- /plan-epic has no form for an epic that already has stories (HLD open question 1). The first story is a lead decision on the method and its cost.
- Board edits go through `swarm.sh board-pr`. A plan board PR gets a codex review.
- It carries no `stage:`: it is board work, and it outlives v0.48.0.

**Areas:** board/epics, board/stories, board/hld, AGENTS.md

**Your part:**

- You: agree, on the order board PR, the depends_on lines, the changed groups and patch table, and the pointer line added to the Go rewrite HLD. The four groups as the HLD writes them cannot hold (contradictions 1 to 4).
- You, with the lead: decide how the re-read runs and what it may cost, before group 1 builds (HLD open question 1). It is this epic's first lead story.
- You: say go on each port story the carve-out lists again on a re-read board PR (HLD:473).
- You: clear the issue closures the re-check proposes, in one go, on the re-check board PR.
- Lead: finish stage2-exit only after the order PR has merged.
- Lead: run each epic's re-read through the planning commands, and finish its gate only after the re-read PR merges. The same holds for the later epics, after this epic has left the board.
- Lead: post each issue's re-check result, and put the draft epic file on the board in a board PR.

**Decided (2026-12-13), the re-read method (order-reread-method):**
The user chose a script pass, then an agent on what it flags: "Script, then agent", answered in the lead's session on 2026-12-13.
For each gated epic, the lead runs a read-only script over the epic's stories first: it checks that each cited file still exists on origin/main, that each cited line range and function name still resolves, and that each `touches` file is still there.
One read-only survey agent per epic then reads only the stories the script flags, and proposes keep, drop or re-scope for each.
The cost cap is one survey agent per epic, plus the one codex review the re-read board PR gets.
Two epics are re-read at once at most (the user's choice, 2026-12-13), so the machine stays near today's load.
The lead runs the script, starts the agent, writes the re-read board PR and runs its codex review; the user gives the go on the carve-out stories that PR lists.
A story whose bash is gone is dropped, and the PR says why.
A story whose lines or callers moved is re-scoped to where they are now.
A changed story the carve-out covers is listed again for the user's go, then set by step 6 of its gate.

## Order walk after readers-exit

Run 2026-12-16 by order-walk-after-exit on main at f5cdfc9b (readers-exit finished in #2228), with live status from .swarm/board-state, on a copy of the board (order-board's scripts from #2145, `swarm.sh unblock` 0.48.1 per step, no `swarm.sh next`).

- The cycle walk finds no cycle (549 items, 3988 edges).
- On the live board, and at every one of 48 walk steps while port-merge's file is there and after, no code, docs or chore story under the Go rewrite HLD is ready outside port-merge's closure, groups 1 to 4 and port-board-pr, and none is ready with an open depends_on. No `hold --lead` was needed.
- Every depends_on line order-board added is on main: port-merge on port-step-up and port-lead-wait, port-merge on all 18 port-conduct stories, and reread-<epic> on all 22 gated epics.

```
cycle walk: nodes=549 edges=3988 cycle: none
live board before step 1: ready outside port-merge's closure: none ; ready with an open depends_on: none
step 1: 0 ready {} gates=[] outside=none open=none
step 2: 68 ready {'port-agent-starts': 11, 'port-release': 16, 'port-board-pr': 11, 'port-wait-pr': 16, 'stage3-order': 1, 'port-wait-agent': 13} gates=['reread-port-board-writers'] outside=none open=none
step 3: 36 ready {'port-agent-starts': 11, 'port-board-pr': 3, 'port-board-writers': 8, 'port-wait-pr': 4, 'port-release': 6, 'port-wait-agent': 4} gates=[] outside=none open=none
step 4: 12 ready {'port-board-pr': 3, 'port-board-writers': 3, 'port-release': 2, 'port-agent-starts': 1, 'port-wait-agent': 1, 'port-wait-pr': 2} gates=[] outside=none open=none
step 5: 4 ready {'port-agent-starts': 1, 'port-release': 2, 'stage3-order': 1} gates=['reread-port-merge-base'] outside=none open=none
step 6: 16 ready {'port-merge-base': 12, 'port-release': 1, 'stage3-order': 3} gates=['reread-port-close', 'reread-port-story', 'reread-port-tell'] outside=none open=none
step 7: 52 ready {'port-merge-base': 5, 'port-tell': 13, 'port-story': 15, 'port-close': 19} gates=[] outside=none open=none
step 8: 19 ready {'port-merge-base': 4, 'port-story': 8, 'port-tell': 4, 'port-close': 1, 'port-wait-agent': 2} gates=[] outside=none open=none
step 9: 10 ready {'port-merge-base': 3, 'port-story': 1, 'port-close': 3, 'port-board-pr': 1, 'port-tell': 1, 'port-wait-agent': 1} gates=[] outside=none open=none
step 10: 4 ready {'port-board-pr': 1, 'port-close': 2, 'port-tell': 1} gates=[] outside=none open=none
step 11: 4 ready {'port-close': 3, 'stage3-order': 1} gates=['reread-port-reconcile'] outside=none open=none
step 12: 20 ready {'port-reconcile': 18, 'port-close': 2} gates=[] outside=none open=none
step 13: 4 ready {'port-reconcile': 4} gates=[] outside=none open=none
step 14: 3 ready {'port-reconcile': 2, 'port-board-pr': 1} gates=[] outside=none open=none
step 15: 1 ready {'port-board-pr': 1} gates=[] outside=none open=none
step 16: 1 ready {'port-board-writers': 1} gates=[] outside=none open=none
step 17: 1 ready {'port-board-writers': 1} gates=[] outside=none open=none
step 18: 1 ready {'port-story': 1} gates=[] outside=none open=none
step 19: 1 ready {'port-story': 1} gates=[] outside=none open=none
step 20: 2 ready {'-': 1, 'stage3-order': 1} gates=['reread-port-conduct', 'reread-port-review-agent'] outside=none open=none
step 21: 16 ready {'port-conduct': 1, 'port-review-agent': 15} gates=[] outside=none open=none
step 22: 3 ready {'port-review-agent': 2, 'port-reconcile': 1} gates=[] outside=none open=none
step 23: 4 ready {'port-review-agent': 1, 'port-reconcile': 2, 'port-wait-agent': 1} gates=[] outside=none open=none
step 24: 3 ready {'port-review-agent': 2, 'port-reconcile': 1} gates=[] outside=none open=none
step 25: 1 ready {'port-reconcile': 1} gates=[] outside=none open=none
step 26: 1 ready {'stage3-order': 1} gates=['reread-port-merge'] outside=none open=none
step 27: 19 ready {'port-merge': 19} gates=[] outside=none open=none
step 28: 2 ready {'port-merge': 2} gates=[] outside=none open=none
step 29: 2 ready {'port-merge': 2} gates=[] outside=none open=none
step 30: 12 ready {'port-conduct': 11, '-': 1} gates=['reread-port-step-up'] outside=none open=none
step 31: 24 ready {'port-step-up': 21, 'port-conduct': 3} gates=[] outside=none open=none
step 32: 12 ready {'port-conduct': 1, 'port-step-up': 10, 'port-wait-agent': 1} gates=[] outside=none open=none
step 33: 6 ready {'port-step-up': 5, 'port-wait-agent': 1} gates=[] outside=none open=none
step 34: 4 ready {'port-conduct': 1, '-': 1, 'port-step-up': 2} gates=['reread-port-lead-wait'] outside=none open=none
step 35: 13 ready {'port-conduct': 1, 'port-lead-wait': 11, 'port-step-up': 1} gates=[] outside=none open=none
step 36: 3 ready {'port-conduct': 1, 'port-lead-wait': 2} gates=[] outside=none open=none
step 37: 1 ready {'port-lead-wait': 1} gates=[] outside=none open=none
step 38: 2 ready {'port-lead-wait': 2} gates=[] outside=none open=none
step 39: 2 ready {'-': 2} gates=['reread-lead-wait-fixes', 'reread-port-upgrade'] outside=none open=none
step 40: 22 ready {'lead-wait-fixes': 3, 'port-upgrade': 19} gates=[] outside=none open=none
step 41: 5 ready {'lead-wait-fixes': 1, 'port-upgrade': 4} gates=[] outside=none open=none
step 42: 3 ready {'lead-wait-fixes': 1, 'port-upgrade': 2} gates=[] outside=none open=none
step 43: 1 ready {'-': 1} gates=['reread-port-guard'] outside=none open=none
step 44: 10 ready {'port-guard': 10} gates=[] outside=none open=none
step 45: 5 ready {'port-guard': 5} gates=[] outside=none open=none
step 46: 1 ready {'port-guard': 1} gates=[] outside=none open=none
step 47: 1 ready {'port-guard': 1} gates=[] outside=none open=none
step 48: 0 ready {} gates=[] outside=none open=none
check finds a story ready outside port-merge's closure at any step: False
order-board's lines on main: port-merge on 2 epics, port-merge on 18 of 18 port-conduct stories (left the board: none), reread-<epic> on 22 gated epics
missing: none
```
