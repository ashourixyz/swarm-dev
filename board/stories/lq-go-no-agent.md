---
kind: code
status: blocked
epic: helpers-flow-queues
port: true
depends_on: [flowq-py-numbers, flowq-py-time-text, helpers-shared-base, helpers-shared-sections]
needs: flowq-py-numbers: Median, Fixed and Int. flowq-py-time-text: FromISO, Timestamp and FromTimestamp.; helpers-shared-base (the store file methods) and helpers-shared-sections (the runner that sends a ported section through the binary): this epic is planned ahead of them, so every story waits until both land
touches: [internal/leadqueue/noagent.go, internal/leadqueue/noagent_test.go, internal/leadqueue/testdata/noagent.json]
estimate_lines: 295
easy: false
---

# Go that nothing runs yet: lead_queue's no-agent items and their table

Needs the number rules from flowq-py-numbers and the time rules from flowq-py-time-text. internal/leadqueue/noagent.go, as flow_lead_queue.py:188-322: the starts come in, and the name limit comes in as SWARM_AGENT_NAME_MAX's raw value, read as int(value or 32) through pyfmt.Int as Python reads it (:219), after the day table has printed; a bad value comes back as Python's message, for lq-switch to fail with below that table; each name a line may give maps to its story, a story's own slug first, so a story named review-<x> is never x's review agent; the loop over upgrade (by epic, backlog or -, never a failed step-up), lead-woken, failed step-up lines, a reconcile reopen, no-agent, step-up:failed and failed starts, starts, closes, review and kept, tell and hold; open alerts once built and still waiting; per local day items, median and max at .0f (- when none entered), woken_while_working, and open, given as the lines Python prints. Board reads (AlertWaiting, StoryEpic, Stories) go through an interface this file declares, which lq-go-board's methods satisfy; its test uses a fake. internal/leadqueue's three files are built at once: each declares only unexported names prefixed by its own file (board, waits, noAgent), and board.go alone has the package comment. A Go table pins each case to what the Python gave, recorded once into internal/leadqueue/testdata/noagent.json; the PR shows the run. Cases: a failed review-agent start while the builder runs, upgrades naming -, backlog and an epic, a failed step-up then step-up:failed, a reopen then a start, a story named review-x, a limit of 20, a limit that is no number, a wake with nothing waiting.

**Done when:**
- (1) The Go test passes. (2) On a worktree copy without .git it goes red when a story named review-x is taken for x's review agent, when an upgrade clears a step-up-failed item, and when a failed start while the builder runs opens the item. The PR quotes the FAIL lines. (3) go test ./internal/layers/, go test ./... and scripts/select-tests.sh --run pass.
