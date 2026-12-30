---
kind: code
status: blocked
port: true
epic: port-leftovers
depends_on: [comparison-run-gone]
needs: comparison-run-gone (tests/diff_allow.py and tests/diff_run.sh, the only readers of the allow lists, are gone)
touches: [scripts/allow/stage-1, scripts/allow/stage-2, scripts/allow/stage-4, scripts/allow/README.md, tests/diff_fixtures_ci_gate.sh, tests/diff_fixtures_dropped.sh, tests/diff_fixtures_dropped_entry.sh, tests/diff_fixtures_flow_throughput.sh, tests/diff_fixtures_merge_rule.sh, tests/diff_fixtures_release_stage.sh]
estimate_lines: 20000
easy: false
---

# Delete the allow lists of stages 1, 2 and 4

Needs comparison-run-gone: once tests/diff_allow.py and tests/diff_run.sh are gone, nothing reads these lists.

Delete scripts/allow/stage-1, scripts/allow/stage-2, scripts/allow/stage-4, scripts/allow/README.md. Mend any comment or doc line that names them.

**Done when:**
- `git grep` on each deleted path finds no reader outside board/ and docs/port-leftovers/; the PR shows the command.
- CI is green and the PR changes under 300 files.
