---
kind: code
status: ready
fix: true
depends_on: []
touches: [internal/next/idle.go:IdleEpicLines, internal/next/step.go:plan why, internal/next/idle_test.go, internal/next/step_test.go, tests/idle_epic_test.sh, commands/swarm.md:no plan running, commands/plan-epic.md:Closing, docs/reference-building.md:no plan running]
estimate_lines: 100
easy: false
---

# next says the plan's lead is done and its reviewers come next

Needs nothing. Fixes https://github.com/ashourixyz/swarm-dev/issues/3087. The PR body has `Fixes #3087`, so the merge closes it.

Once a plan's lead has written `.swarm/<epic>/lead.json` and its pane is closed, `next` prints `idle: epic <epic> has no plan running`, as if nothing had happened. When the epic is the step, the why says it has no stories yet.

When `lead.json` parses, is newer than the epic's file, and no `codex.json`, `critic.json` or `skeptic-*.json` as new exists, both say the lead is done with its count of stories and that the reviewers come next. Keep the `idle: epic <epic> ` prefix and the exit. An old plan's `lead.json` counts for nothing.

**Done when:**
- Tests cover a fresh lead.json, a stale one, one that does not parse, and one with a reviewer's file beside it, for the idle line and the step.
- The three docs quote the new line.
