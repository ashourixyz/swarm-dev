---
kind: code
status: blocked
epic: helpers-flow-queues
port: true
depends_on: [flowq-py-numbers, flowq-py-time-text, helpers-shared-base, helpers-shared-sections]
needs: flowq-py-numbers: Median, P90 and Fixed. flowq-py-time-text: FromISO, Timestamp and FromTimestamp.; helpers-shared-base (the store file methods) and helpers-shared-sections (the runner that sends a ported section through the binary): this epic is planned ahead of them, so every story waits until both land
touches: [internal/leadqueue/waits.go, internal/leadqueue/waits_test.go, internal/leadqueue/testdata/waits.json]
estimate_lines: 295
easy: false
---

# Go that nothing runs yet: lead_queue's event rows, stop, waits, per-day table and closing row

Needs the number rules from flowq-py-numbers and the time rules from flowq-py-time-text. internal/leadqueue/waits.go, as flow_lead_queue.py:118-186 and :324-327: ReadEvents (events.tsv read once through Store in text mode, as flow_lead_queue.py opens it), ParseEvents (5 fields, the outcome without its tail, :129) and Stop (the earlier of now and the day after --until, :118), which lq-switch's short root calls; the current build's kept line; keeping and dropped; ENTER and LEAVE; a kept child held by an open parent opens and ends nothing; an unblock drops a kept item; the last close since; a review enters only when merge is not agent or the story costs money; items left open while still waiting, or dropped; per local day of the start, items, the median and max minutes at .0f and the open names; and the closing row (items, median, nearest-rank p90, max; - with none), each table given as the lines Python prints. Board reads go through an interface this file declares, which lq-go-board's methods (StillWaiting, BlockedNow, CostsMoney) satisfy, so this story needs no code of it; its test uses a fake. internal/leadqueue's three files are built at once: each declares only unexported names prefixed by its own file (board, waits, noAgent), and board.go alone has the package comment. A Go table pins each case to what the Python gave, recorded once into internal/leadqueue/testdata/waits.json; the PR shows the run. Cases: a kept line inside a close, a later close --drop that drops nothing, a kept child unblocked, a review with merge = agent and costs none, an item past stop, an item with no leaving line still in review, a time that does not parse, a line of 4 fields.

**Done when:**
- (1) The Go test passes. (2) On a worktree copy without .git it goes red when a merge line ends a wait, when the keeping close's own line counts as the drop, and when an item that left after stop is not open. The PR quotes the FAIL lines. (3) go test ./internal/layers/, go test ./... and scripts/select-tests.sh --run pass.
