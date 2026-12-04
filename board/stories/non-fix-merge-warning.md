---
kind: code
status: ready
fix: true
touches: [bin/lib/merge.sh:merge_pr, docs/reference-merging.md:retro, tests/merge_rules_test.sh]
estimate_lines: 150
easy: false
---

# `swarm.sh merge` says when a story PR will force the next release to be a minor

From the v0.33.0 retro. #1184 (go-py-decode) was Go port work, but its story had no `port: true`. Nobody saw it until the v0.32.1 patch was refused on 2026-12-04, which pushed the codex fix into a minor and a retro.

When `swarm.sh merge` merges a story PR in swarm-dev's own repo whose story has neither `fix: true` nor `port: true` (the same read the patch gate makes at bin/lib/board.sh:1725), it prints one line before the merge: `note: <slug> has no fix: true or port: true, so the next release after it is a minor`. It merges as before. A story with either flag prints nothing new.

**Done when:**
- A fixture story PR with neither flag merges and prints the note naming the slug.
- A fixture with `port: true` merges and prints no note.
- Both are in tests/merge_rules_test.sh and fail when the fix is removed.
