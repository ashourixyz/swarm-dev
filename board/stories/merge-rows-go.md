---
kind: code
status: blocked
epic: port-merge
port: true
fix: true
depends_on: [merge-protected-record-go, readers-exit, port-merge-base, port-reconcile, port-release, port-wait-pr]
needs: merge-protected-record-go: the Go writer of the same protected: state this story's protected_holds reads; the epics this one waits on (readers-exit, port-merge-base, port-reconcile, port-release, port-wait-pr): port-merge's list, as every port-merge story carries it
touches: [bin/lib/board.sh:merge_rows, bin/lib/board.sh:costs_tags, bin/lib/board.sh:protected_holds, bin/lib/board.sh:dropped_lines_what, bin/lib/merge.sh:_next-reads rows, internal/next/mergerows.go, internal/next/mergerows_test.go, cmd/swarm/next_reads_rows.go, tests/status_merge_rows_test.sh, scripts/allow/stage-3/merge-rows-go.md]
estimate_lines: 250
easy: false
---

# Port status's merge rows to Go, and stop calling a PR the swarm merges "awaiting your merge"

Filed by order-status-rows-port (stage3-order), settling the Go rewrite HLD's open question 2 before group 3 builds. lead-loop.md:31 pointed here. It ships in patch 3, with port-merge (stage3-order's Order section).

`swarm.sh status` builds its awaiting-your-merge rows in bash, through the `_next-reads rows` arm (bin/lib/merge.sh:2234-2246 at bbcd54de1, in next_bridge_reads, which cmd/swarm/next_arms.go's rows kind reads). That arm reads four helpers no port story carries: merge_rows (bin/lib/board.sh:1061-1074), costs_tags (:973-989), protected_holds (:999-1016) and dropped_lines_what (:1054). protected_holds has two more bash callers, lead_heads (bin/lib/lifecycle.sh:1222) and `_lead-reads holds` (:1573-1576); once this port lands they run the binary (P3). The line numbers the lead story cited (merge.sh:3198-3209, lifecycle.sh:3155 and :3521), and this story's own at c6a367027 (merge.sh:3359-3372, board.sh:1144-1157, lifecycle.sh:3157 and :3524), have since moved to these.

The bug it carries: merge_rows prints `awaiting your merge` (board.sh:1070-1073) for every PR of an item in review, including a PR the swarm merges itself under `merge = agent` or an agreed HLD's `merge` grant. The user reads a merge as theirs when it is not.

It lives in internal/next beside waiting.go, which already reads these rows, and touches no internal/merge, guard, internal/release or env: code, so it is `blocked`, not `later`. It ports only the `rows` kind; loop-exit's open decision on the other ownerless bridge arms (board/epics/loop-exit.md:32) stays there. If it runs past about 300 lines, split it: the four helpers first, then merge_rows with the fix.

Fix inside the port: its test proves the fix and its allow entry names each line the fix changes (scripts/allow/stage-3/merge-rows-go.md).

**Done when:**
- `swarm.sh status` prints no `awaiting your merge` row for a reviewed PR of a story under `merge = agent`, nor for one under an agreed HLD that grants `merge` with `merge = human`. A row the user does merge (a protected path, dropped base lines, `costs: money` with merge_costs off, `merge = human` with no grant) still prints, with its tag. One test case each; falsified by reverting the fix.
- On every other case of the rows arm's tests, the Go prints the same rows, tags and order as the bash, and the differential run shows the same output.
- lead_heads and `_lead-reads holds` read protected_holds from the binary, and their tests pass unchanged.
