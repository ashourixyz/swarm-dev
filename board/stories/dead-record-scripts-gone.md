---
kind: code
status: ready
port: true
epic: port-leftovers
depends_on: []
touches: [internal/boardsnap/testdata/record.sh, internal/brief/testdata/checklist/record.sh, internal/brief/testdata/conduct_rules/record.sh, internal/brief/testdata/review_gates/record.sh, internal/brief/testdata/review_green/record.sh, internal/brief/testdata/review_head/record.sh, internal/brief/testdata/rules/record.sh, internal/closebuild/testdata/decide/record.sh, internal/closepanes/testdata/panes/record.sh, internal/conductornote/testdata/ready/record.sh, internal/conductornote/testdata/story/record.sh, internal/ghshim/testdata/cond/record.sh, internal/graph/testdata/costs/record.sh, internal/initproject/testdata/board/record.sh, internal/leadagents/testdata/lines/record.sh, internal/leadagents/testdata/stuck/record.sh, internal/leadagents/testdata/unpushed/record.sh, internal/leadprompt/testdata/record.sh, internal/leadstart/testdata/fixrun/record.sh, internal/leadstop/testdata/started/record.sh, internal/merge/testdata/contents/record.sh, internal/merge/testdata/direct/record.sh, internal/next/testdata/conduct/record.sh, internal/next/testdata/holds/record.sh, internal/next/testdata/idle/record.sh, internal/next/testdata/ready/record.sh, internal/next/testdata/release/record.sh, internal/next/testdata/report/record.sh, internal/next/testdata/stage/record.sh, internal/next/testdata/step/record.sh, internal/next/testdata/waiting/record.sh, internal/noagent/testdata/events/record.sh, internal/noagent/testdata/exit/record.sh, internal/noagent/testdata/lines/record.sh, internal/prqueue/testdata/bases/record.sh, internal/prqueue/testdata/events/record.sh, internal/prqueue/testdata/heads/record.sh, internal/prqueue/testdata/plans/record.sh, internal/prqueue/testdata/review/record.sh, internal/prqueue/testdata/stops/record.sh, internal/questionwaits/testdata/record.sh, internal/reconcile/testdata/board/record.sh, internal/reconcile/testdata/build/record.sh, internal/reconcile/testdata/gone/record.sh, internal/restart/testdata/restart/record.sh, internal/review/testdata/heads/record.sh, internal/review/testdata/mark/record.sh, internal/reviewagent/testdata/record.sh, internal/rung/testdata/diff/record.sh, internal/rung/testdata/start/record.sh, internal/stacked/testdata/lines/record.sh, internal/stacked/testdata/parents/record.sh, internal/stepup/testdata/story/record.sh, internal/tellhandoff/testdata/record.sh, internal/unblock/testdata/record.sh]
estimate_lines: 6300
easy: false
---

# Delete the 55 record scripts that can no longer run

Needs nothing. 55 record.sh scripts source bin/lib/, which is gone. Delete the ones docs/port-leftovers/tools.tsv marks `delete`, and keep the 11 it marks `keep`. The recorded answers in testdata/ stay. Mend the comments in Go tests that say to run a deleted script: say the answer was recorded from the bash that v0.49.1 shipped.

**Done when:**
- Each deleted script fails at its `source bin/lib/` line on main; the PR shows one command that checks all 55.
- `go test ./...` passes and no file in testdata/ but the scripts changed.
