---
kind: code
status: ready
fix: true
epic: reliability
touches: [internal/merge/dropped_counts.go, internal/merge/dropped_stack.go, internal/merge/dropped_test.go]
estimate_lines: 150
---

# Stop dropped-lines counting a stacked parent's line twice once the parent is squash-merged

`swarm.sh merge` held PR #2156 (grants-money-hold) on 2026-12-15 for one dropped base line, the `}` at cmd/swarm/grants.go:85. Nothing was dropped: `git diff origin/main HEAD -- cmd/swarm/grants.go` removes no lone `}`. The branch was stacked on grants-held-lines. It got the parent's commits twice: once through its own merge of story/grants-held-lines (a622ba7), and again through main's squash of #2149 (7119a20), merged in later. The count in internal/merge/dropped_counts.go (the sums near :151) counted the brace on both paths, so the merge read as dropping one. The builder, the review agent, a second builder and the conductor all checked it by hand, and the user merged it by hand.

Make the count treat a merged parent's commit on the PR side and its squash on the base side as one change, which dropped_counts.go's comment at :151-154 says it already does for a line new to the file. Extend that to a line the parent's PR moved or re-added, as the `}` here was. droppedStack (dropped_stack.go) already reads the stacked parent's squash. Use that to recognise the pair.

**Done when:**
- A dropped_test.go case built from #2156's shape fails before the fix and passes after: a base with a squash of the parent, and a branch that merged the parent's branch and later the base. The case reports no dropped line.
- The existing dropped-lines cases still pass, including one where a stacked branch really drops a base line, which is still reported.
