---
kind: lead
status: ready
epic: stage3-order
touches: [board/stories/merge-rows-go.md]
---

# Lead: put a port story for status's merge rows (merge_rows and its helpers) on the board, carrying the awaiting-your-merge fix

Board PR, kind: lead; HLD open question 2, settled before group 3 builds. lead-loop.md:31 points here. reread-port-merge waits on this story by depends_on. merge_rows (bin/lib/board.sh:1144-1157) has no port story, and nor do the helpers it reads: costs_tags (:1056), protected_holds (:1082) and dropped_lines_what (:1137). status reads them through the `_next-reads rows` arm (bin/lib/merge.sh:3198-3209). protected_holds also has two bash callers: `_lead-reads holds` (bin/lib/lifecycle.sh:3521) and lead_heads (:3155). Write story merge-rows-go under port-merge, beside merge-protected-record-go, which ports the writer of the same protected: state. The fix then ships in patch 3. The lead may pick port-reconcile or port-lead-wait instead, and says why. Write it `blocked`, under port-merge's shared rules, with a non-empty depends_on: [merge-protected-record-go, readers-exit, port-merge-base, port-reconcile, port-release, port-wait-pr], port-merge's list as every port-merge story carries it. A blocked story with an empty depends_on is never readied (internal/unblockscan/unblockscan.go:191-193). Mark it `fix: true`, with its test file and scripts/allow/stage-3/merge-rows-go.md in touches. Its Done when line: status no longer says `awaiting your merge` (board.sh:1153-1156) for a PR the swarm merges, under merge = agent or an HLD merge grant. Bash callers of protected_holds run the binary (P3). If it touches internal/merge, the guard, internal/release or env:, write it `later` and list it for your go under the carve-out; its depends_on stays as above. If it runs past about 300 lines, split it: the helpers first, then merge_rows with the fix. It ports only the `rows` kind. loop-exit's open decision on the other ownerless bridge arms (board/epics/loop-exit.md:32) stays there.

**Done when:**
- The board PR adds merge-rows-go under the named epic, `blocked` or `later`. It names the patch the story ships in, and has a Done when line for the awaiting-your-merge fix under merge = agent and under an HLD merge grant.
- Its own depends_on is non-empty; the PR quotes the line. Its touches name the bash of merge_rows, costs_tags, protected_holds and dropped_lines_what, and the fix's test file.
- The PR quotes `grep -l merge_rows board/stories` finding it, and a walk finding no cycle.
