---
kind: code
status: ready
fix: true
touches: [bin/lib/board.sh:non_fix_change, docs/reference-merging.md:The retro gate, tests/non_fix_test.sh]
estimate_lines: 140
easy: false
---

# A Dependabot or Renovate version bump does not stop the next release being a patch

The patch gate (`non_fix_change`, bin/lib/board.sh) passes a patch only when every change since the tag comes from a `fix: true` story, a fix-main build or, in swarm-dev's own repo, a tests-only change or a `port: true` story's tests. A PR with no story is no fix. On 2026-12-06 the user merged Dependabot's https://github.com/ashourixyz/swarm-dev/pull/1233, which only moves pinned GitHub Action SHAs. That turned the planned v0.36.1 patch into v0.37.0, a minor that needs a retro.

Count as a fix a merged PR that meets all of these:
- Its author is `dependabot[bot]` or `renovate[bot]`, as GitHub records it.
- Its head branch starts `dependabot/` or `renovate/`.
- It changes only dependency pins: files under `.github/workflows/` and `.github/actions/`, `go.mod`, `go.sum`, or a lock or manifest file the bot names.

Any other PR with no story is still no fix. `next` and `merge --release` read the same rule, and the patch's `retro gate:` line names a bot bump among the change kinds it passed. docs/reference-merging.md § The retro gate gets the rule as its own line.

**Done when:**
- With a fake history whose only change since the tag is a Dependabot PR that moves a workflow's pinned SHA, the patch passes. This is in tests/non_fix_test.sh.
- A Dependabot PR that also changes a file outside the list, a PR from another author on a `dependabot/` branch, and a bot's PR on another branch name are each no fix.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
