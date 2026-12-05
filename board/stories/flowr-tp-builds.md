---
kind: code
status: blocked
epic: helpers-flow-reviews
port: true
depends_on: [flowq-py-time-text, flowq-py-numbers, helpers-shared, helpers-flow-queues]
needs: flowq-py-time-text (helpers-flow-queues, no PR yet): pyfmt's FromISO, NaiveAware, Timestamp, LocalDate and FromTimestamp, and pytext's Text, Lines and Strict. flowq-py-numbers (helpers-flow-queues, no PR yet): pyfmt's Median, P90, Round, G, Fixed and Int; this epic is planned ahead of helpers-shared and helpers-flow-queues, so every story waits until both land; helpers-shared (the shared Go helpers) and helpers-flow-queues (the section runner, rows scene, BoardLog and the time and text rules): this epic is planned ahead of them, so every story waits until both land
touches: [internal/throughput/builds.go, internal/throughput/builds_test.go, internal/throughput/testdata/builds.json]
estimate_lines: 270
easy: false
---

# Go that nothing runs yet: throughput's build spans, builders at once and longest chain

Needs FromISO, Timestamp and FromTimestamp from flowq-py-time-text and Fixed from flowq-py-numbers. A new rules package internal/throughput, builds.go, as flow_throughput.py:24-82, over values the section hands it (no file, process or clock):
- Builds: each outcomes row zipped with its builder line in agents.tsv order; a start from started, else the date's local midnight, a log-less retry starting no earlier than its slug's last build ended; its first close line (close or close:<x>, by slug or agent name) at or after its start, before the slug's next build with a known start, that no earlier build took; else its session log's last time; the end cut to local midnight after --until; the builds dated in the window, by epic and all;
- Running: builders_mean at .2f and builders_max, an end before a start at one time;
- Chain: the longest depends_on chain among the given slugs, a slug seen once per path.
A Go table pins each case to what python3 printed, recorded once into internal/throughput/testdata/builds.json, so the test starts no python3 and outlives the .py; the PR shows that python3 run. Cases: a log-less retry, a build never closed with a retry after it, a close after --until, two builds closing at one time, a damaged date, a depends_on cycle and a dep outside the slugs.

**Done when:**
- (1) The table test passes. (2) On a worktree copy without .git it goes red when a log-less retry starts before its earlier build ended, when a build takes a close that its slug's next build bounds, and when an end and a start at one time overlap in builders_max. The PR quotes the FAIL lines. (3) gofmt -l . prints nothing, and go vet ./..., go test ./internal/layers/, go test ./... and scripts/select-tests.sh --run pass.
