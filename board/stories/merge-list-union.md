---
kind: code
status: ready
fix: true
risk: high
touches: [bin/lib/merge.sh:base_merge, docs/reference-merging.md:base merge conflicts, tests/merge_base_moved_test.sh]
estimate_lines: 250
easy: false
---

# `swarm.sh merge` resolves a conflict that is only in an append-only list file by keeping both sides

On 2026-12-05, reviewed and green story PRs kept failing at the last step. The swarm's merge brought main into the PR and CI went green. Then GitHub refused the merge: "Pull Request has merge conflicts", because main had moved again while CI ran (https://github.com/ashourixyz/swarm-dev/pull/1219, https://github.com/ashourixyz/swarm-dev/pull/1230). Almost every Go-port PR adds a row to the same list files, and between 2026-12-04 20:00 and 2026-12-05 10:00 UTC, docs/port/swarm-names.tsv was the file most merges changed. Each conflict went back to a builder, whose fix is always the same: keep both sides. Its new head then needs CI and a review again, and can conflict again.

When the swarm's merge of the base into a story PR's branch conflicts, and every conflicted file is on a fixed list of append-only list files (docs/port/*.tsv, tests/nopy_list.txt, tests/speed_list.txt, scripts/test-map.tsv), and every conflict hunk is one where both sides only add lines (neither side deletes or changes a base line), the merge resolves it by keeping both sides' lines (ours, then theirs). It commits the resolution signed with the brief's trailers, pushes it, and waits for CI on that head as it does for any base merge. A conflict in any other file, or a hunk where either side changes or deletes a line, stops as today and goes to the builder. The dropped-lines check runs on the resolved head, as on any other.

**Done when:**
- A fixture PR whose base merge conflicts only in docs/port/swarm-names.tsv, where both sides added rows, lands after one resolved base merge, and the resolved file has both sides' rows.
- The same fixture where the PR's side changed a base row (not only added) stops and names the builder, as today.
- A fixture conflicting in docs/port/swarm-names.tsv and in a non-list file stops, as today.
- The resolution commit is signed.
- Each case is in tests/merge_base_moved_test.sh and fails when its part of the fix is removed (proved on a worktree copy, as AGENTS.md says).
