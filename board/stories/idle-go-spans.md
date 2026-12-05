---
kind: code
status: blocked
epic: helpers-flow-queues
port: true
depends_on: [flowq-py-time-text, flowq-py-numbers, helpers-shared-base, helpers-shared-sections]
needs: flowq-py-time-text: FromISO, Timestamp and FromTimestamp. flowq-py-numbers: Int. eventsoutcome.Outcome and Store.Stat are on main.; helpers-shared-base (the store file methods) and helpers-shared-sections (the runner that sends a ported section through the binary): this epic is planned ahead of them, so every story waits until both land
touches: [internal/idleslots/spans.go, internal/idleslots/spans_test.go, internal/idleslots/testdata/spans.json]
estimate_lines: 290
easy: false
---

# Go that nothing runs yet: idle_slots' builds, conductor runs and ready spans

Needs the time rules from flowq-py-time-text and Int from flowq-py-numbers. internal/idleslots/spans.go, as flow_idle_slots.py:96-105 and :140-221: the ok events with their times and outcomes; readies, reviews, conducts, closes, stops and reports by full name (a Full func comes in, which idle-go-board provides); ConductorRuns: the backlog's two names (SWARM_BACKLOG_CONDUCTOR's value comes in), ends at closes, report lines, and the report file's mtime through Store.Stat, capped at hi; Builds in agents.tsv order: a known start, or 00:00 local on its day and no earlier than the slug's build before it ended; the first unused stop by index from b0 to the next known start; SentBack, Readied, BuiltSince; and the ready spans before each build, from ready_wait_min (read through pyfmt.Int, its error returned for idle-switch to fail with, as int(w) raises at :213) or the last readying event. lo and hi come in. internal/idleslots' three files are built at once: each declares only unexported names prefixed by its own file (board, spans, sweep), and board.go alone has the package comment. A Go test pins each case to what the Python body gave, recorded once into internal/idleslots/testdata/spans.json; the PR shows the run. Cases: two closes in one second, a close at the next build's start, a build with no start after an ended one, a kept event and its close in one second, a reset after ready_wait's start, a report line with and without a time, both backlog names, a report file's mtime ending a run.

**Done when:**
- (1) The Go test passes. (2) On a worktree copy without .git it goes red when two stops in one second are taken as one, when a close at the next build's start goes to the later build, and when SentBack counts the close after a review. The PR quotes the FAIL lines. (3) go test ./internal/layers/, go test ./... and scripts/select-tests.sh --run pass.
