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
