---
kind: code
status: blocked
epic: port-status
port: true
depends_on: [next-window-go, foundation-exit, port-lead-queue-agents]
needs: next-window-go: internal/reportwindow's deadline, cut reads and skipped line.; the epics this one waits on (foundation-exit, port-lead-queue-agents): this epic is planned ahead of them, so every story waits until they land
touches: [internal/status/report.go, internal/status/report_test.go, internal/status/testdata/, scripts/test-map.tsv:internal/status row]
estimate_lines: 290
easy: false
---

# Go that nothing runs yet: status's sections, their order, their deadline and their time lines

Needs next-window-go (internal/reportwindow). New rules package internal/status, Report rule for rule from status_report (bin/lib/merge.sh:4592-4692). The No agent section: outside herdr, the list failed, the parse or ps failed, or its lines, with `no-agent: ` dropped and `step-up failed: X,` written `X (step-up failed),`, and nothing when there are none. The Agents fallbacks (no list inside and outside herdr, no pane list), else the rows and the Upgrade block as given. Stacked, Waiting on you and Next each run only while the deadline is ahead (report_due, which next-window-go leaves to status), else `<Section>: skipped (over N s)`. Stacked prints only when it has lines. Waiting on you puts the question rows first; without --all the `  blocked:` rows become `  N blocked stories wait on others (swarm.sh status --all lists them)`; `  nothing` when empty. Next's lines are indented, then the idle lines given the step (Next's first line). The skipped line comes last. With SWARM_REPORT_TIMES=1, `time: <section> <s.mmm>` goes to the given stderr for no-agent, agents, stacked, waiting, next, idle and total. Every read is a func in Deps; times come through internal/clock. Go testdata records the bash's outputs. Its scripts/test-map.tsv row.

**Done when:**
- (1) The Go test passes, each want as the bash printed it: outside herdr; each No agent text; each Agents fallback; a section due past the deadline; the blocked count with and without --all; nothing waiting; Next with an idle line; the skipped line; the time lines in order on a fake clock. (2) On a worktree copy without .git it goes red when the blocked rows show without --all and when a section past the deadline still runs. The PR quotes the FAIL lines. (3) go test ./... (internal/layers included) and scripts/select-tests.sh --run pass.
