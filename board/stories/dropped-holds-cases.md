---
kind: code
status: ready
epic: reliability
touches: [tests/dropped_holds_test.sh, tests/dropped_holds_cases/, scripts/test-map.tsv:internal/merge/dropped row, scripts/test-map.tsv:tests/dropped_holds_cases row]
estimate_lines: 290
easy: false
---

# List every dropped-lines hold that ended in the window, and pin the hand-merged ones as cases run through the real bash path

First step of goal 28 (HLD:382): read before any fix. The window is the HLD's, 2026-11-13 to 2026-12-13 (HLD:91), and the figures came from optimise's rule: holdCases and holdFindings (internal/optimise/records.go:289-382). That rule counts in its total a hold that ended with a swarm.sh merge ok, as well as one merged by hand (:316-319, :328-336). Today's local events.tsv gives 41 ended and 25 merged by hand from 2026-11-13T00:00Z, before the last-commit test, so pin the window's end to the telemetry read of 2026-12-13 and reconcile against the HLD's 36 and 15. Write tests/dropped_holds_cases/inventory.tsv: one row per dropped-lines hold that ended in the window, with its PR URL, its head at the hold, the first file and line from its events.tsv held: line, and its disposition. A disposition is one of: hand merge with no commit after the hold, hand merge with a commit after it, hand merge whose last commit gh could not give, or ended by a swarm.sh merge ok. Read the commits after one `gh api rate_limit`. Then add one case file per hand merge with no commit after the hold (the HLD's 15). Each file holds the PR URL, the held line, minimized base, main, branch and merge trees, the inputs bash dropped_lines reads, `expect: hold` and a `dropped:` line. The inputs are the story slug (for --own), the base-merged and base-resolved event lines (for the skips), and the gh answers merged_parent and --pr read (for --merged and the Merge after line) (bin/lib/merge.sh:1199-1312). The `dropped:` line names the lines the merge dropped, or says `nothing` with the cause the check flagged. A hand merge alone does not prove nothing was dropped (HLD:111). tests/dropped_holds_test.sh builds each case in a temp repo with a bare origin and a gh stub, as tests/dropped_lines_test.sh:1160-1215 does, and runs bash `swarm.sh dropped-lines --story <slug>`, so --own, --merged, --pr and the skips come from bash as merge passes them. It compares the verdict to `expect:`, and the first printed file and line to the real hold's. For each case whose `dropped:` names lines, it also runs the case with those lines put back in its merge tree and wants a pass, so a case held for some other reason goes red. Tests only: no change to internal/merge or bin/lib/merge.sh.

**Done when:**
- tests/dropped_holds_cases/inventory.tsv has one row per dropped-lines hold that ended in the window by holdCases' rule, each with PR URL, held head, first file and line, and disposition, and marks the rows the HLD's 36 and 15 hold.
- tests/dropped_holds_cases/ has one case file per hand merge with no commit after its hold, each with its PR URL, held line, trees, bash inputs, `expect: hold` and a `dropped:` line.
- tests/dropped_holds_test.sh runs every case through bash `swarm.sh dropped-lines --story`, passes on main's check, and each verdict's first file and line equal the real hold's in events.tsv.
- Each case with named dropped lines passes once those lines are put back in its merge tree.
- On a copy of the worktree without .git, changing one case's `expect:` to pass makes the runner fail naming that case.
- The PR body gives the window and its end, the counts found beside the HLD's 15 of 36 with the reason for any gap, one line per cause the `nothing` cases share with the cases it covers, and the rate_limit read before the gh reads.
