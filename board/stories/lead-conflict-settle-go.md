---
kind: code
status: blocked
epic: lead-wait-fixes
fix: true
depends_on: [lqa-stuck-go, prq-pr-lines-go, readers-exit, port-lead-wait]
needs: lqa-stuck-go: stuck.go's LEAD_PR_HEADS records and the conflict first seen per head. prq-pr-lines-go: PRLines and its UNKNOWN rule.; the epics this one waits on (readers-exit, port-lead-wait): this epic is planned ahead of them, so every story waits until they land
touches: [internal/leadagents/settle.go, internal/leadagents/settle_test.go, internal/prqueue/prs.go:PRLines unsettled URLs, internal/prqueue/prs_test.go:unsettled cases]
estimate_lines: 150
easy: false
---

# Go that nothing runs yet: which conflicting heads are not settled, and PRLines keeping their conflict: line as for UNKNOWN

Needs lqa-stuck-go: internal/leadagents' stuck.go, its LEAD_PR_HEADS records with the conflict first seen per head, and its naming rule; prq-pr-lines-go: internal/prqueue's PRLines and its UNKNOWN rule.
The Go half of lead-conflict-settle, split out so neither PR passes about 300 lines. lead-conflict-settle wires it. Nothing passes it a set yet, so no output changes, and it has no allow entry.
(1) New internal/leadagents/settle.go: stuckUnsettled, a pure func over stuck's head records and the start of the run's last heads pass whose open-PR read succeeded (LEAD_PRS_AT). A CONFLICTING head is unsettled while its conflict first seen is at or after that start, so no earlier heads pass read it CONFLICTING. A conflict first seen before that start is settled, a conflict an earlier run first saw included. A MERGEABLE or UNKNOWN head, or a PR no longer open, is never in the set. On main the records are StuckLines' pr-heads rows, `<slug> <head> <first seen> <conflict first seen, or ->` (internal/leadagents/stuck.go:67), built at :149-170 and rewritten with WriteAtomic at :172-174. LEAD_PRS_AT is internal/leadwait's prsAt (loop.go:111), moved only after an open-PR read that succeeded and a write that took (poll.go:159-168). With LEAD_PRS_AT at 0 (no good open-PR read yet this run, loop.go:111, restack.go:35), stuckUnsettled returns nothing, so every conflict: line prints as today. A run whose first open-PR reads fail never hides one.
(2) internal/prqueue/prs.go: PRLines takes the unsettled URLs beside the stuck ones and treats each as it treats UNKNOWN: it keeps LEAD_SEEN's conflict: line for that PR and prints no new one. PRLines takes a struct, PRLinesInput (prs.go:180-193), so the set is a new field of it beside Stuck, and no caller changes in this story. Its UNKNOWN rule is prs.go:241-244, and the conflict: line it prints is :245-248.
Unexported names start with stuck (lqa-stuck-go's rule). No bash, docs or fixture changes.

**Done when:**
- A Go test: with LEAD_PRS_AT 0, stuckUnsettled returns nothing for a CONFLICTING head, and PRLines prints its conflict: line.
- (1) Go tests for stuckUnsettled: a head first read CONFLICTING on the latest pass is unsettled; the same head whose conflict first seen is before that pass's start is settled; a conflict an earlier run first saw, before this run's first pass, is settled; MERGEABLE, UNKNOWN and a PR no longer open are not in the set. (2) Go tests for PRLines: an unsettled URL prints no conflict: line and keeps LEAD_SEEN's, as UNKNOWN does; with no set, every case of prq-pr-lines-go's testdata passes unchanged. (3) On a worktree copy without .git: with the comparison reversed, (1)'s first case goes red; with PRLines ignoring the set, (2)'s first case goes red; the PR quotes the FAIL lines. (4) gofmt -l . prints nothing; go vet ./... and go test ./... pass, the layer checks included.
