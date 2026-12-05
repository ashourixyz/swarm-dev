---
kind: code
status: blocked
epic: helpers-flow-queues
port: true
depends_on: [cih-go-reads, flowq-py-numbers, flowq-py-time-text, helpers-shared-base, helpers-shared-sections]
needs: cih-go-reads: Capped, Stop, Conclusions, Tally, PRRuns, FAILED and LOG_SECONDS. flowq-py-numbers: Fixed. flowq-py-time-text: FromISO and Timestamp. iface.Repo.Run is on main.; helpers-shared-base (the store file methods) and helpers-shared-sections (the runner that sends a ported section through the binary): this epic is planned ahead of them, so every story waits until both land
touches: [internal/cihealth/flaky.go, internal/cihealth/flaky_test.go, internal/cihealth/testdata/flaky.json]
estimate_lines: 270
easy: false
---

# Go that nothing runs yet: ci_health's flaky test files

Needs the reads and the cap from cih-go-reads, Fixed from flowq-py-numbers and the time rules from flowq-py-time-text. internal/cihealth/flaky.go, as flow_ci_health.py:122-127 and :211-311: origin (`git remote get-url origin` through Repo.Run with a bound; the https, git@ and ssh github.com forms, lowercased; none for anything else); Suspects; FailedFiles (gh run view --log-failed under LOG_SECONDS through Capped; scripts/test.sh's FAIL and TIMEOUT lines right after the job, step and time prefix); GroupFiles; FlakyTests, whose window runs come in as a function that cih-switch wires to WindowRuns, so this story needs no window code; FlakyRows; SummaryLines with the Stop's reason. Every unexported package-level name this file adds starts with its own file's word (window, time, flaky), since the three are built at once in one package. A Go test pins each case to what flaky_tests gave over a scripted gh and window, recorded once into internal/cihealth/testdata/flaky.json; the PR shows the run. Cases: a FAIL line quoted inside a test's output, a TIMEOUT line, a BOM before the time, a log gh cannot read, the cap reached, the limit spent, an origin over ssh and over https with .git, no origin.

**Done when:**
- (1) The Go test passes. (2) On a worktree copy without .git it goes red when an indented FAIL line counts, when origin keeps the repo's case, and when FlakyTests reads past the cap. The PR quotes the FAIL lines. (3) go test ./internal/layers/, go test ./... and scripts/select-tests.sh --run pass.
