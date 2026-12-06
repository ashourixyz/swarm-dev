---
kind: docs
status: ready
fix: true
touches: [commands/plan-epic.md:critic, commands/plan-hld.md:critic]
estimate_lines: 60
easy: true
---

# The plan critic asks for the smallest plan that meets Done when

A user of another swarm saw the planner over-build. For a simple hourly DNS check it planned a yearly drill, a chosen drill date and four owner decisions, and they dropped the whole epic. A user of another swarm reported this on 2026-12-06. The user asked to ship it in the next release.

Add to the critic's brief in commands/plan-epic.md and commands/plan-hld.md one question it answers for the whole plan: the smallest set of stories that meets the epic's **Done when**. The critic names each story, `lead` step or decision the plan adds beyond that, as a finding of kind `over-built`, with what it would drop. The lead adopts or declines it as with any finding.

**Done when:**
- Both commands' critic briefs carry the question and the `over-built` kind.
- tests/doc_check_test.sh passes.
