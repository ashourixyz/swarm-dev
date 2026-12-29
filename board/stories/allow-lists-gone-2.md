---
kind: code
status: blocked
port: true
epic: port-leftovers
depends_on: [comparison-run-gone]
needs: comparison-run-gone (tests/diff_allow.py and tests/diff_run.sh, the only readers of the allow lists, are gone)
touches: [scripts/allow/stage-3]
estimate_lines: 31000
easy: false
---

# Delete the allow lists of stage 3

Needs comparison-run-gone: once tests/diff_allow.py and tests/diff_run.sh are gone, nothing reads these lists.

Delete scripts/allow/stage-3. Mend any comment or doc line that names them.

**Done when:**
- `git grep` on each deleted path finds no reader outside board/ and docs/port-leftovers/; the PR shows the command.
- CI is green and the PR changes under 300 files.
