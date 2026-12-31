---
kind: code
status: ready
fix: true
loop: true
depends_on: []
touches: [internal/merge/dropped_stack.go:sides, internal/merge/dropped_stack.go:parent, internal/merge/dropped_stack_test.go:TestDroppedStackStops, internal/brief/review_rules.go:reviewRulesDroppedRule, internal/brief/testdata/review, docs/reference-merging.md:Held for dropped base lines]
estimate_lines: 150
easy: false
---

# A stacked child whose parent is still open waits instead of counting a dropped-lines stop

**Scope:**

- Fixes [#3293](https://github.com/ashourixyz/swarm-dev/issues/3293).
- `droppedStack.sides` starts its stop with `stacked parent open: ` when every stacked parent is open. The exit stays 2 and the check still refuses to pass such a merge.
- The review brief's dropped-lines rule treats an exit 2 with that prefix as a wait, not a failure: no second run, no builder nudge, the round stops with `held: <slug> waits for <parents> to merge`, which the conductor's stop rule already handles.
- Docs: reference-merging.md names the prefix and what the review agent does with it.

**Done when:**
- `TestDroppedStackStops`' open-parent case wants the prefix; a stop for a squash not on main, or a body with no Merge after line, has none. It fails with the prefix on every stop.
- A brief test holds the new rule text, and each review brief golden carries it.
- A test of `merge`'s dropped hold with an open parent still gets `DroppedHoldUnchecked`, not a pass.
