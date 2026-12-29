---
kind: code
status: blocked
port: true
epic: port-leftovers
depends_on: [comparison-run-gone, allow-lists-gone-1]
needs: comparison-run-gone (tests/diff_allow.py and tests/diff_run.sh, the only readers of the allow lists, are gone), allow-lists-gone-1 (scripts/allow/ stages 1, 2 and 4 are gone, so the scripts/allow/** map row matches nothing once stage-3 goes)
touches: [scripts/allow/stage-3, tests/diff_fixtures_agentnames.sh, tests/diff_fixtures_next_report.sh, tests/diff_fixtures_release_docs.sh, tests/diff_fixtures_rules.sh, tests/diff_fixtures_tell_ladder.sh, tests/diff_fixtures_tidy.sh, tests/diff_fixtures_unknown.sh, tests/diff_fixtures_watch.sh, tests/select_tests_test.sh, scripts/test-map.tsv:allow row]
estimate_lines: 31000
easy: false
---

# Delete the allow lists of stage 3

Needs comparison-run-gone: once tests/diff_allow.py and tests/diff_run.sh are gone, nothing reads these lists.

Delete scripts/allow/stage-3. Mend any comment or doc line that names them.

Once stage-3 goes too, nothing is left for the `scripts/allow/**` row of scripts/test-map.tsv or for the case in tests/select_tests_test.sh that tests only that row. Remove both here, and have this PR merge after allow-lists-gone-1's.

**Done when:**
- `git grep` on each deleted path finds no reader outside board/ and docs/port-leftovers/; the PR shows the command.
- CI is green and the PR changes under 300 files.
