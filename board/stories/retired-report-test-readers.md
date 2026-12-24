---
kind: code
status: blocked
epic: bash-retired
port: true
depends_on: [flowr-tests-model-fit, log-finding-port, flow-port, loop-exit, port-frame]
needs: flowr-tests-model-fit: model_fit_test.sh's flow-driven section checks and the fixes() it keeps. log-finding-port: log_finding_test.sh as it leaves it. flow-port: flow_test.sh as it leaves it.; the epics this one waits on (loop-exit, port-frame): this epic is planned ahead of them, so every story waits until they land
touches: [tests/model_fit_test.sh:fixes, tests/log_finding_test.sh:finding_rows checks, tests/flow_test.sh:gh cache check, internal/report/moved_checks_test.go, internal/ghcache/moved_checks_test.go, docs/port/tests.tsv:rows of the three report tests, docs/port/copies.tsv:rows of the three report tests]
estimate_lines: 220
easy: false
---

# Tests-only: model_fit, log_finding and flow tests stop importing report.py and gh_cache.py

Needs flowr-tests-model-fit (helpers-flow-reviews: model_fit_test.sh's section checks drive swarm.sh flow; its fixes() still imports report.rework_of, which that story keeps), log-finding-port (port-board-writers: log_finding_test.sh as it leaves it) and flow-port (port-reports: flow_test.sh as it leaves it). Tests only. Three tests import shared modules no story removes: tests/model_fit_test.sh:250,273 (report.rework_of), tests/log_finding_test.sh:70,96 (report.finding_rows) and tests/flow_test.sh:456 (gh_cache and report). On the base, list every such import in them (git grep); one in another file is retired-py-test-readers' or stops the story for the lead. Each check drives the public command whose output the function feeds: model_fit's rework through `swarm.sh outcomes`' rework column or flow's model_fit section, finding_rows through `swarm.sh retro`'s findings or log-finding's recorded row, flow's gh-cache check through `swarm.sh flow` with the gh stub. Where no command shows a value, the check moves to a Go test of the Go copy (internal/report's ReworkOf or Findings.FindingRows, internal/ghcache) in a new file, with the same want strings, and the PR names each such move. Every want string stays. Their docs/port/tests.tsv rows drop py, and docs/port/copies.tsv rows naming them go.

Re-read (2026-12-24, reread-bash-retired, main 07122aafa): lines only. The three imports are as planned (log_finding_test.sh:70,96 unchanged), and docs/port/copies.tsv's rows for them are :39-42. The upstream stories have merged. The other test importers on main are retired-py-test-readers' now.

**Done when:**
- (1) git grep over the three tests finds no import, run or sys.path entry of a bin/lib .py. (2) Each passes through make test TESTS=, and any Go test it adds passes. (3) On a worktree copy without .git with bin/lib/*.py deleted, each still passes. On that copy, each turns one check red, the PR quoting the FAIL lines: ReworkOf's fixes-text rule broken in the Go; a finding row's reviewer dropped in the Go; the gh cache's limit line changed in the Go. (4) tests/port_tests_list_test.sh and scripts/select-tests.sh --run pass.
