---
kind: code
status: blocked
epic: helpers-flow-queues
port: true
depends_on: [helpers-shared-base, helpers-shared-sections]
needs: helpers-shared-base (the store file methods) and helpers-shared-sections (the runner that sends a ported section through the binary): this epic is planned ahead of them, so every story waits until both land
touches: [internal/pyfmt/numbers.go, internal/pyfmt/numbers_test.go, internal/pyfmt/testdata/numbers.json]
estimate_lines: 230
easy: false
---

# Go that nothing runs yet: Python's median, nearest-rank p90, round, int() and number formats, for the flow sections

Nothing unmerged: a new rules package. internal/pyfmt, with its package comment in numbers.go, holds the Python number rules the sections print through, so no port writes its own (P3):
- Median: statistics.median (the middle, or the mean of the two middles);
- P90: the nearest rank the sections take as s[-(-9*n//10)-1] of a sorted list, index ceil(0.9n)-1;
- Round: round() to an int, halves to even on the float's exact value (holds, panes, idle_slots);
- G: format(x, "g"): 6 significant digits, exponent form below 1e-4 and from 1e6, trailing zeros cut;
- Fixed: f"{x:.Nf}", -0.0 printed as Python prints it;
- Int: int() of a string as Python reads it (whitespace around it, a sign, digits with single underscores between, any Unicode decimal digit), failing with Python's message `invalid literal for int() with base 10: <repr>`, the repr quoted and escaped as Python writes a str (time_in_state's int(r[...]) has no guard).
internal/pyfmt is built by two stories at once (this and flowq-py-time-text): numbers.go declares only unexported names that start with num, and time.go only ones that start with time. A Go table pins each case to what python3 printed, recorded once into internal/pyfmt/testdata/numbers.json, so the test starts no python3 and outlives the sections; the PR shows the python3 run. Cases: odd and even counts, one value, ints and floats, 0.5, 1.5, 2.5 and -2.5, 0.125 at 2 places, 1e-5, 123456, 1234567, 1e16, -0.0; for Int ' 7 ', '1_0', '+3', '1__0', an Arabic-Indic digit, '', "x'y" and '1.5'.

**Done when:**
- (1) The table test passes. (2) On a worktree copy without .git it goes red when Round rounds halves away from zero, when P90 takes ceil(0.9n) as its index, when G keeps trailing zeros, and when Int's message quotes "x'y" with single quotes. The PR quotes the FAIL lines. (3) gofmt -l . prints nothing, and go vet ./..., go test ./internal/layers/, go test ./... and scripts/select-tests.sh --run pass.
