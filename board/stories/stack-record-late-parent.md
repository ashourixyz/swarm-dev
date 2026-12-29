---
kind: code
status: ready
depends_on: []
touches: [cmd/swarm/stack_allow.go, cmd/swarm/reconcile_arms.go, internal/guard/stackmerge.go:StoryMergeRefusal, docs/reference-merging.md:merge of another story branch, docs/reference-building.md:Stacked builds]
estimate_lines: 100
easy: false
---

# A parent added to depends_on after a story started can be merged in as the docs say

docs/reference-merging.md and the guard's own refusal say a builder may merge a parent's branch once a Stacked line in `swarm.sh status` names it. The guard reads only the story's stack record, which a story's start or a restack nudge writes, so a parent added to `depends_on` later is refused (#3063 on #3060, 2026-12-29, retro v0.50.0). Confirm that on the base first. Then make the two agree: the step that puts a merged board edit in place adds an open parent to the record, or the docs and the refusal say what is true. The guard must keep refusing every branch the story's merged `depends_on` does not name.

**Done when:**
- A Go test adds a parent to a started story's `depends_on` on the base and sees the outcome the docs give, and a branch not in `depends_on` is still refused.
- The docs and the refusal text match it.
