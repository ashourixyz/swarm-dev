---
kind: lead
status: ready
epic: stage3-order
touches: [board/epics/stage3-order.md:Decided]
---

# Lead: decide with the user how a port epic's stories are re-read against main, and what it may cost

HLD open question 1, and this epic's first lead story. /plan-epic has no form for an epic that already has stories. Stage 3 and 4 hold 260 to 488 stories to re-read. Every gate waits on this story by depends_on. The lead proposes a method and **You:** decide it, with its cost. Options: (a) a read-only survey agent per epic checks each story's cited file:line, functions and touches against main and proposes keep, drop or re-scope; then one board PR with one codex review. (b) A cheap script pass first (do the cited paths and line ranges still hold?), with an agent only on the flagged stories. (c) A /plan-epic re-read form. That is a code change, so it becomes its own story in an epic you name: this epic changes no code. Record the decision as a dated **Decided** paragraph at the end of board/epics/stage3-order.md, after **Your part**, in a board PR (kind: lead). order-board adds its **Order** section after **Done when**, so the two PRs do not touch the same lines.

**Done when:**
- board/epics/stage3-order.md has a dated **Decided** paragraph naming the method, the cost cap per epic, how many epics are re-read at once and who runs each step. Your go is quoted.
- It says what a re-read does with a story whose bash is gone (dropped, with why), one whose lines or callers moved (re-scoped), and a changed one the carve-out covers (listed again for your go, then set by step 6 of the gate).
