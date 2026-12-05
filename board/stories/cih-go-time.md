---
kind: code
status: blocked
epic: helpers-flow-queues
port: true
depends_on: [cih-go-reads, flowq-py-numbers, flowq-py-time-text, helpers-shared-base, helpers-shared-sections]
needs: cih-go-reads: HeadRuns, PRRuns, Tally, Drop and the state. flowq-py-numbers: Median and Fixed. flowq-py-time-text: FromISO and Timestamp. report.PRKey is on main.; helpers-shared-base (the store file methods) and helpers-shared-sections (the runner that sends a ported section through the binary): this epic is planned ahead of them, so every story waits until both land
touches: [internal/cihealth/time.go, internal/cihealth/time_test.go, internal/cihealth/testdata/time.json]
estimate_lines: 290
easy: false
---

# Go that nothing runs yet: ci_health's windowed PRs, health row, CI time and trend

Needs the PR reads from cih-go-reads, the number rules from flowq-py-numbers and the time rules from flowq-py-time-text. internal/cihealth/time.go, as flow_ci_health.py:33-38, :313-392 and :394-404: secs (None for a missing or unparsed time); Windowed (the github.com PRs of the rows dated in the window, --epic's alone, one per report.PRKey), which cih-switch calls; Health's row (prs, heads, ci_min_median at .1f, red_runs_per_pr at .2f, flakes) and the PRs left out; CITime per PR from its newest head's runs and its slowest run's jobs; Summary; and Trend per repo against the window before, a PR in both counted in this one, each given as the lines Python prints. Every unexported package-level name this file adds starts with its own file's word (window, time, flaky), since the three are built at once in one package. A Go test pins each case to what those functions gave over a scripted gh, recorded once into internal/cihealth/testdata/time.json; the PR shows the run. Cases from tests/ci_health_test.sh's PRs: a flaky head, a startup_failure, a cancelled run rerun to green, an unparsed createdAt, an old head not among the commits, a PR in both windows, a job name with control characters, a row off github.com.

**Done when:**
- (1) The Go test passes. (2) On a worktree copy without .git it goes red when a cancelled run counts as red, when an unparsed createdAt adds minutes, and when a PR in both windows counts in the window before. The PR quotes the FAIL lines. (3) go test ./internal/layers/, go test ./... and scripts/select-tests.sh --run pass.
