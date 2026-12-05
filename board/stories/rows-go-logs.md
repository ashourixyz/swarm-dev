---
kind: code
status: blocked
epic: helpers-reports
port: true
depends_on: [go-report-logs, helpers-shared-base, helpers-shared-sections]
needs: go-report-logs (helpers-shared-report, no PR yet): report.SessionLog, LogLines, Turns and Prices (internal/report/logs.go). Store.Glob and pyjson.Decode are on main.; helpers-shared-base (the store file methods) and helpers-shared-sections (the runner that sends a ported section through the binary): this epic is planned ahead of them, so every story waits until both land
touches: [internal/outcomesrows/logs.go, internal/outcomesrows/logs_test.go, internal/outcomesrows/testdata/logs]
estimate_lines: 240
easy: false
---

# Go that nothing runs yet: outcomes_rows.py's session log readers (slug, pulls, start, usage), in internal/outcomesrows

Needs SessionLog, LogLines, Turns and Prices from go-report-logs. Go that nothing runs yet (P10; rows-switch switches it). internal/outcomesrows gains outcomes_rows.py's per-build log readers in its own file, rule for rule:
- SlugOf (:6-15): the first logged cwd's last part when its parent ends -wt, else the agents.tsv name;
- Pulls (:17-28): each URL once, in the order of its last mention; '-' for a log that reads as nothing;
- StartedOf (:30-39): the first timestamp of that exact form, cut to the second, with Z;
- Usage (:56-70): the builder's own four token counts and USD, and its subagents' by model in Prices' key order, else other. A subagent turn has parent_tool_use_id or isSidechain set, or sits in subagents/*.jsonl beside the log. One seen set spans them.
JSON lines decode through pyjson.Decode, and a line that is no object is skipped as Python's AttributeError skips it. outcomes_rows.py is a script. The Go test starts no python3, so it outlives the .py (internal/trust/trust_test.go's pattern): each case's answer sits in internal/outcomesrows/testdata/logs/ (the logs, and the slug, pulls, started, token and cost columns outcomes_rows.py printed for them, dollar amounts at two places), recorded once from a run of outcomes_rows.py whole over them, and the PR shows that python3 run. Logs: tests/outcomes_test.sh's and tests/subagent_cost_test.sh's, a gz copy, a log damaged midway, a subagents folder with [ in its path, a model no price matches.

**Done when:**
- (1) The Go test passes, byte for byte, over those logs. (2) On a worktree copy without .git it goes red when SlugOf ignores the -wt rule, when Pulls keeps the first mention's order, and when Usage counts a sidechain turn as the builder's. The PR quotes the FAIL lines. (3) go test ./... and scripts/select-tests.sh --run pass.
