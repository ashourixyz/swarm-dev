---
kind: code
status: blocked
epic: helpers-flow-queues
port: true
depends_on: [helpers-shared-base, helpers-shared-sections]
needs: Nothing unmerged: report.LocalDay (internal/report/text.go:452) and pytext.DecodeIgnore and DecodeReplace (internal/pytext/decode.go) are on main.; helpers-shared-base (the store file methods) and helpers-shared-sections (the runner that sends a ported section through the binary): this epic is planned ahead of them, so every story waits until both land
touches: [internal/pyfmt/time.go, internal/pyfmt/time_test.go, internal/pyfmt/testdata/time.json, internal/pytext/text.go, internal/pytext/text_test.go, internal/pytext/testdata/text.json, internal/pytext/decode.go:package comment]
estimate_lines: 280
easy: false
---

# Go that nothing runs yet: Python's fromisoformat, timestamps, local days and text-mode reads, for the flow sections and helpers-reports' ports

Nothing unmerged: LocalDay from internal/report and the decoders from internal/pytext are on main. internal/pyfmt/time.go and internal/pytext/text.go hold the one copy (P3) of the rules every port of a Python time or text read takes: this epic's sections, and helpers-reports' oj-go-phases (Secs), oj-go-waits (its line reads), retro-incidents-reaped-go and handover-slugs-go, which wait on this story.
- FromISO: datetime.fromisoformat(t.replace("Z", "+00:00")) as python3 3.11 and later read it, not report.MergeTime's narrower set (internal/report/text.go:320-326): a fraction of any length after . or , cut (not rounded) to microseconds, any one character between date and time, an hour alone, the basic forms, an offset with seconds. It gives a naive time as local and a date alone as local midnight, and says whether the time is aware. Where python3 versions differ, the Go follows the one the PR records with, and the PR names it.
- NaiveAware: Python's TypeError texts `can't compare offset-naive and offset-aware datetimes` and `can't subtract offset-naive and offset-aware datetimes`, which a section fails with where Python compares, sorts or subtracts a naive and an aware time.
- Timestamp: .timestamp(): an aware time's whole microseconds over 1e6, a naive time's local seconds plus microseconds/1e6, the two roundings Python makes.
- LocalDate: .astimezone().date().isoformat(); FromTimestamp gives date.fromtimestamp's and datetime.fromtimestamp's local day, microseconds rounded half to even.
- Text: a file read in text mode with errors="ignore" or "replace", \r\n and a lone \r read as \n; Lines splits it as `for line in f` does, each line keeping its \n, the last without one when the file has none (run_times' and test_runs' torn-line rule); Strict decodes subprocess's text=True output with the same newline rule, failing on bytes that are not UTF-8. internal/pytext/decode.go's package comment says text mode's newline translation is not the package's job (:6-8); it says Text does it.
time.go declares only unexported names that start with time and has no package comment (flowq-py-numbers writes it in numbers.go). Times read in time.Local, which TZ sets, as Python's do. A Go table pins each case to what python3 printed under TZ=America/New_York, recorded once into internal/pyfmt/testdata/time.json and internal/pytext/testdata/text.json; the PR shows the run. Cases: Z, +05:30, -00:00, +05:30:15, a naive time, a date alone, fractions of 1, 2, 3, 4, 6 and 9 digits, a comma fraction, 20261001T090000, T09, a space for T, a naive time on a DST change day, a timestamp ending .9999996, a case where the two timestamp roundings differ, \r\n, a lone \r, bad UTF-8, no final newline.

**Done when:**
- (1) The table tests pass. (2) On a worktree copy without .git they go red when FromISO reads a naive time as UTC, when it refuses a 9-digit fraction or rounds it, when Timestamp gives a naive time the aware rounding, and when Lines keeps a lone \r inside a line. The PR quotes the FAIL lines. (3) gofmt -l . prints nothing, and go vet ./..., go test ./internal/layers/, go test ./... and scripts/select-tests.sh --run pass.
