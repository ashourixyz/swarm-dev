---
kind: code
status: blocked
epic: port-status
port: true
depends_on: [foundation-exit, port-lead-queue-agents]
needs: the epics this one waits on (foundation-exit, port-lead-queue-agents): this epic is planned ahead of them, so every story waits until they land
touches: [internal/stacked/parents.go, internal/stacked/parents_test.go, internal/stacked/testdata/parents/, scripts/test-map.tsv:internal/stacked parents row]
estimate_lines: 180
easy: true
---

# Go that nothing runs yet: the parents a stacked build stacked on

Needs no story. New rules package internal/stacked, its package comment in parents.go. Parents(rows, child, mode) is stacked_parents (bin/lib/merge.sh:4466-4492), rule for rule. It takes the `stacked <child>` event whose outcome starts `ok (on `, with a `; left <p>: ...` part per left-out parent, read through internal/eventsoutcome.Outcome (on main). The event counts when a later ok `story <child>` row follows it, or no story row has yet. A story that failed, a close or a reset (with or without a `:` suffix) drops it. A later ok story with no stacked event has none. Modes: none (merged in, then left out), on and left. The events log comes in as rows the wiring reads. Go testdata records the bash's outputs. This is the one Go copy handover-brief-go and review-brief-switch call (contradictions). Its scripts/test-map.tsv row for internal/stacked/parents*.go, so it maps to tests whichever of it and stacked-lines-go merges first.

**Done when:**
- (1) The Go test passes, each want as the bash printed it: every parent, on and left for one left-out parent, two, and none; a stacked event with no story after it; one that a failed story, a close, a `close:` and a reset each follow; a later ok build with no stacked event; another child's rows; an outcome with a key=value tail. (2) On a worktree copy without .git it goes red when a close no longer drops the event and when the tail stays in the outcome. The PR quotes the FAIL lines. (3) go test ./... (internal/layers included) and scripts/select-tests.sh --run pass.
