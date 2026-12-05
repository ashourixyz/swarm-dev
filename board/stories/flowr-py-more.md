---
kind: code
status: blocked
epic: helpers-flow-reviews
port: true
depends_on: [flowq-py-numbers, flowq-body-fixture, helpers-shared, helpers-flow-queues]
needs: flowq-py-numbers (helpers-flow-queues, no PR yet): internal/pyfmt/numbers.go, its package comment, Fixed and Int's repr, which this story moves to Repr. flowq-body-fixture (helpers-flow-queues, no PR yet): the flow sections row in scripts/test-map.tsv, which this story extends; this epic is planned ahead of helpers-shared and helpers-flow-queues, so every story waits until both land; helpers-shared (the shared Go helpers) and helpers-flow-queues (the section runner, rows scene, BoardLog and the time and text rules): this epic is planned ahead of them, so every story waits until both land
touches: [internal/pyfmt/floats.go, internal/pyfmt/floats_test.go, internal/pyfmt/testdata/floats.json, internal/pyfmt/numbers.go:Int's repr, internal/pyfmt/numbers.go:Fixed, scripts/test-map.tsv:flow sections row]
estimate_lines: 280
easy: false
---

# Go that nothing runs yet: Python's float(), round to n places, statistics.mean, a str's repr and date.fromisoformat, for this epic's sections

Needs numbers.go from flowq-py-numbers and the flow sections test-map row from flowq-body-fixture. internal/pyfmt/floats.go (unexported names start with flt) holds the Python rules this epic's sections print through that helpers-flow-queues' pyfmt lacks, one copy each (P3):
- Float: float() of a str (whitespace around it, a sign, underscores between digits, an exponent, inf, infinity and nan in any case), ok false where Python raises ValueError: epic_totals' and model_fit's num;
- RoundTo: round(x, n) for n of 0 or more, halves to even on the float's exact value: review_loops' and reviewers' round(x, 1);
- Mean: statistics.mean of ints, each an int64 or a BigInt as pyjson decodes it (internal/pyjson/json.go:5): their exact sum over the count, rounded once to float64: predictions;
- Repr: repr() of a str, with the quote and escapes Python picks: features' {landed!r}. numbers.go's Int quotes its value the same way; it calls Repr, and its own copy goes;
- DateFromISO: date.fromisoformat as python3 3.11 and later read it (YYYY-MM-DD, YYYYMMDD, the week forms), failing where it raises: features' landed_day.
numbers.go's Fixed prints nan, inf and -inf as Python's format does (nan, inf, -inf); this story makes it so if flowq-py-numbers did not. A Go table pins each case to what python3 printed, recorded once into internal/pyfmt/testdata/floats.json, so the test starts no python3 and outlives the .py; the PR shows that python3 run. Cases: '1_0', '1__0', ' 2.5 ', '-inf', 'NaN', '1e3', '', 'x'; RoundTo of 0.25, 0.35 and 2.675 at 1 and 2 places; Mean of [1, 2], [1, 2, 2], one value, [9007199254740993, 0, 0] (its sum, 2^53+1, is not exactly representable in float64: python3 prints the mean as 3002399751580331 at .0f, and a mean rounded twice as 3002399751580330), [2^62, 2^62, 2^62] (a sum past int64) and [10^20, 1] (a value past int64); Repr of "x'y", 'a"b', a tab and a non-ASCII letter; DateFromISO of 2026-10-01, 20261001, 2026-W40-3 and 2026-10-01T09:00.
scripts/test-map.tsv: flowq-body-fixture's flow sections row gains internal/reviewloops/**, internal/reviewers/**, internal/flowcost/**, internal/mergeins/** and internal/throughput/** (this epic's rules packages), and this epic's section tests: flow_review_loops, review_yield, rework, cost, model_fit, flow_totals, flow_merges and prediction_scores. One row, so the five packages' stories edit no shared line.

**Done when:**
- (1) The table test passes. (2) On a worktree copy without .git it goes red when Float accepts '1__0', when RoundTo rounds 0.25 at 1 place to 0.3, when Mean gives 1 for [1, 2], when it rounds twice (float64 of the sum, then the division; a float64 running sum fails the same case: [9007199254740993, 0, 0] goes red), when it sums in int64 ([2^62, 2^62, 2^62] goes red), when Repr quotes "x'y" with single quotes, and when DateFromISO accepts 2026-10-01T09:00. The PR quotes the FAIL lines. (3) scripts/select-tests.sh for a change to internal/reviewloops/x.go names flow_review_loops_test.sh and the Go floor; the PR quotes it. (4) gofmt -l . prints nothing, and go vet ./..., go test ./internal/layers/, go test ./... and scripts/select-tests.sh --run pass.
