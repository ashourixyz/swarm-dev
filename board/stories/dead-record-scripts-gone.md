---
kind: code
status: ready
port: true
epic: port-leftovers
depends_on: []
touches: [internal/*/testdata/**/record.sh, internal/*/*_test.go (comments that name record.sh)]
estimate_lines: 6300
easy: false
---

# Delete the 55 record scripts that can no longer run

Needs nothing. 55 record.sh scripts source bin/lib/, which is gone. Delete the ones docs/port-leftovers/tools.tsv marks `delete`, and keep the 11 it marks `keep`. The recorded answers in testdata/ stay. Mend the comments in Go tests that say to run a deleted script: say the answer was recorded from the bash that v0.49.1 shipped.

**Done when:**
- Each deleted script fails at its `source bin/lib/` line on main; the PR shows one command that checks all 55.
- `go test ./...` passes and no file in testdata/ but the scripts changed.
