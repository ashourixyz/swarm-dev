---
kind: code
status: ready
fix: true
touches: [internal/merge/dropped.go:restored lines, internal/merge/dropped_test.go:restored cases]
estimate_lines: 120
easy: false
---

# The dropped-lines check flags no line the PR's head has put back

On 2026-12-06, on v0.37.0, `swarm.sh merge` held https://github.com/ashourixyz/swarm-dev/pull/1279 (ci-gate-go-queued) for 5 dropped base lines, the first in `internal/frontmatter/frontmatter_test.go` (`func (failing) Glob(string, string) ([]string, error) { return nil, errFailing }`). The head's copy of that file is identical to main's: `git diff origin/main <head> -- internal/frontmatter/frontmatter_test.go` prints nothing. An older merge in the branch's history dropped those lines, and a later commit put them back. The check is meant to flag only a line the head has not put back (docs/reference-merging.md, `dropped-lines`), so this is a bug. It cost the user a merge by hand.

Find why the check misses that the head has the lines (a count per line that the later restore does not settle, or a comparison against the wrong commit), and fix it so a line the head has, as many times as the base has it, is never flagged.

**Done when:**
- A branch whose old merge dropped base lines that a later commit restored, leaving the file as main has it, is not held. This is in internal/merge/dropped_test.go.
- A branch whose head still lacks a dropped line is held, as today.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
