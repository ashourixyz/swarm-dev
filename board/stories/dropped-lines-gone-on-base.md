---
kind: code
status: ready
fix: true
depends_on: [dropped-go-switch]
needs: dropped-go-switch (the check runs as Go in internal/merge/dropped.go once it merges)
touches: [internal/merge/dropped.go:base still has, internal/merge/dropped_test.go:gone on base cases, docs/reference-merging.md:dropped-lines]
estimate_lines: 120
easy: false
---

# The dropped-lines check flags no line from a file the base has since deleted, and names only the base's own changes to a file the PR deletes

On 2026-12-06 `swarm.sh merge` held 3 of 3 port PRs on the dropped-lines check, and none lost work. The user merged each by hand.

- https://github.com/ashourixyz/swarm-dev/pull/1272 and https://github.com/ashourixyz/swarm-dev/pull/1274 were held on lines of `board/stories/ci-gate-go-signals.md`. Main had deleted that file when its story merged. The check is meant to flag only a line the base still has (docs/reference-merging.md, `dropped-lines`), so a line of a file the base no longer has is a bug in that test. Fix it, so such a line is never flagged.
- https://github.com/ashourixyz/swarm-dev/pull/1229 was held on all 289 lines of `bin/lib/dropped_lines.py`, a file the story deletes on purpose. Main had changed it since the branch point (https://github.com/ashourixyz/swarm-dev/pull/1270), and that change had to be ported into Go. The hold is right: a builder who forgot the port would lose main's change. Keep it, but list only the lines the base added or changed in that file since the head's merge base with it, not the whole file, so the person merging checks just those against the port. A deleted file the base has not changed since the merge base holds nothing.

**Done when:**
- A PR whose merge of the base leaves out a file the base has since deleted gets no line from it. This is in internal/merge/dropped_test.go.
- A PR that deletes a file the base changed since the merge base is still held, and the hold lists only the base's changed lines, not the whole file.
- A PR that deletes a file the base has not changed since the merge base is not held for it.
- A merge that drops a base line in a file both sides keep is still held, as today.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
