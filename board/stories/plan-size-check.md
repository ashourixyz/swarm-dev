---
kind: docs
status: ready
fix: true
touches: [commands/plan-epic.md:report, docs/reference-planning.md:size check]
estimate_lines: 60
easy: true
---

# A plan whose estimate far exceeds its epic's says so in its report

Three epics came in many times their size guess on 2026-12-06: port-step-up about 8,000 lines against about 1,000, and port-close and port-reconcile well over theirs. Nothing in the plan report flags it. Filed for v0.39.0 on 2026-12-06, at the user's request.

The plan report gives the plan's summed estimate_lines beside the epic's stated size, and when the plan is more than twice it, says so first, so the lead can split the epic or tell the user.



**Done when:**
- commands/plan-epic.md's report order puts the size line first when the plan is over twice the epic, and tests/doc_check_test.sh passes.
