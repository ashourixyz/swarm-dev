---
kind: code
status: blocked
epic: reliability
risk: high
fix: true
depends_on: [dropped-holds-cases, dropped-true-holds]
needs: dropped-holds-cases: the `nothing` cases, their causes and the runner on the bash path; dropped-true-holds: the cases that must still hold.
touches: [internal/merge/dropped.go:droppedCheck, internal/merge/dropped.go:droppedScan reads, internal/merge/dropped_counts.go:droppedOwed, internal/merge/dropped_owncut.go, internal/merge/dropped_stack.go, internal/merge/dropped_edits.go, internal/merge/dropped_test.go:false hold cases, internal/merge/dropped_reads_test.go:read error cases, bin/lib/merge.sh:dropped_lines, bin/lib/merge.sh:merged_parent, tests/dropped_holds_cases/, docs/reference-merging.md:§ Merging Held for dropped base lines paragraph, scripts/allow/stage-3/dropped-false-holds-fix.md]
estimate_lines: 200
easy: false
---

# The dropped-lines check stops holding the merges that dropped no line, and still holds a real drop of each fixed shape

Needs from dropped-holds-cases: the `nothing` cases and their causes; from dropped-true-holds: the cases that must still hold. Carve-out: it changes internal/merge, a protected package (HLD:474). The user's go of 2026-12-13 covers it (epic Your part); the board PR writes it `status: blocked` on its two depends_on, so it is ready once both merge. Re-read the cause list first, and fix only the causes it shows. A cause may sit in any of internal/merge/dropped*.go (the scan, its reads, the counts, the own-file cut, the stack scan, the edits). A cause may also sit in bin/lib/merge.sh's scan choice: dropped_lines' base_merged and base_resolved skips, --own, or merged_parent's --merged pairs (:1259-1340). A fix there is small and in place under AGENTS.md:355-359's loop exception, since a false hold stops a merge until a person steps in (HLD:111), and the PR names dropped-switch (port-merge-base). Never flip a case on its label alone: a case goes to `expect: pass` only if its `dropped:` says nothing on main and the PR quotes where the merge or head tree keeps each line the hold printed. A case it cannot show that for stays `expect: hold`. Change no `dropped:` line and no tree in tests/dropped_holds_cases/: only `expect:` lines. For each cause fixed, add a Go test of the nearest real drop of the same shape, which must still exit 1 with its line. Do not change how a missing path is read in a way that lets a failed read count as a file the rev lacks. Today read and named return nil for a path rev lacks (internal/merge/dropped.go:688-711), and Dropped turns any other error into an error (:61-72), which bash dies on (bin/lib/merge.sh:1299-1311). Keep the protected-package import rule (AGENTS.md: protected packages import only each other, iface and clock), and add no process start or file read there. Stay off dropped.go's package comment, which dropped-switch changes. If no `nothing` case's cause holds up on reading, change no check code: keep each such case `expect: hold` with a line saying why. If the causes need more than about 200 lines, fix the ones that cover the most cases, leave the rest `expect: hold` with their cause named, and list them in the PR for a follow-up story the lead plans. Name each changed diff-run line in scripts/allow/stage-3/dropped-false-holds-fix.md.

**Done when:**
- Under tests/dropped_holds_cases/ only `expect:` lines change, and only on cases whose `dropped:` says nothing on main; for each flipped case the PR quotes where the merge or head tree keeps each line the hold printed.
- tests/dropped_holds_test.sh, which runs every case through bash dropped_lines with --own, --merged and --pr as merge passes them, is green with the flipped cases passing and every other case still holding.
- For each cause fixed, a Go test in internal/merge that the false hold now passes, red with the fix removed, and a Go test that the nearest real drop of the same shape still exits 1 with its line, red if the fix is widened; both proved on a worktree copy.
- For each read path the fix changes, a Go test with a failing Repo: the read error still gives an error (bash's exit 1 with no line) or exit 2, never exit 0, and a path whose read failed never counts as a file the rev lacks.
- Once, after `gh api rate_limit`, the fixed tree's `swarm.sh dropped-lines --story <slug>` on each flipped case's real PR and held head exits 0; the PR quotes the run and the rate_limit read.
- tests/dropped_lines_test.sh, go test ./internal/merge/ and go test ./internal/layers/ stay green.
- docs/reference-merging.md's Held for dropped base lines paragraph says what the check no longer holds, one sentence per line.
- If a cause was fixed in bin/lib/merge.sh, the PR names dropped-switch as the port story that picks it up.
