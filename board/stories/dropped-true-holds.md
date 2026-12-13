---
kind: code
status: blocked
epic: reliability
depends_on: [dropped-holds-cases]
needs: dropped-holds-cases: tests/dropped_holds_test.sh, the case file format and tests/dropped_holds_cases/inventory.tsv.
touches: [tests/dropped_holds_cases/]
estimate_lines: 260
easy: false
---

# Pin every other dropped-lines hold in the window as a case that must hold, each with the lines it dropped

Needs from dropped-holds-cases: tests/dropped_holds_test.sh, the case format and tests/dropped_holds_cases/inventory.tsv. Cover every inventory row that dropped-holds-cases did not make a case of: hand merges with a commit after the hold, hand merges whose last commit is unknown, and holds that ended with a swarm.sh merge ok. Those are the HLD's 21 of the 36, which the fix must leave red (HLD:432); they are not all holds a later commit ended. Build each case from the head that was held, before any commit that put lines back, with `expect: hold`. Read the PR to see which lines the merge dropped, and name them on the `dropped:` line. A case whose drop the read cannot show says `dropped: unverified (<why>)`, and its inventory row says so: no case is called true without its lines. Only new case files and inventory notes: the runner and the map rows are dropped-holds-cases'.

**Done when:**
- One case file per inventory row outside dropped-holds-cases' set, each `expect: hold`, with its PR URL, its disposition, and its dropped lines or an `unverified` reason.
- tests/dropped_holds_test.sh passes on main's check over the new cases, and each verdict's first file and line equal the real hold's.
- Every new case with named lines passes the runner's put-back run, so each one holds for the lines it names.
- On a copy of the worktree without .git, changing any one new case's `expect:` to pass makes the runner fail naming it.
- The PR body gives the count found beside the HLD's 21, split by disposition, and the reason for any gap.
