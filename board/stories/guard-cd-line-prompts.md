---
kind: code
status: ready
epic: reliability
fix: true
touches: [commands/plan-epic.md:ground rules sentence, commands/plan-hld.md:Every brief begins sentence, bin/swarm.sh:fallback_brief, tests/plan_epic_test.sh:ground rules checks, tests/plan_hld_test.sh:brief ground rules checks, tests/fallback_reviewer_test.sh:brief checks, docs/reference-merging.md:§ Merging guard forms in briefs line]
estimate_lines: 45
easy: true
---

# Put the guard's cd rule in the planning ground rules and the fallback reviewer's brief

173 of 202 guard blocks were the `cd <dir>;` rule, 90 from the survey role (HLD:110). guard_rule already reaches the builder, review agent and conductor briefs (bin/lib/build.sh:36-47). Add one sentence, `cd <dir> || exit 1 && <command>`, never `cd <dir>; <command>`, to the ground rules every planning brief begins with (commands/plan-epic.md:48, commands/plan-hld.md:111), and to fallback_brief's opening paragraph. The fallback brief is fallback_brief in bin/swarm.sh:1428-1452, not bin/lib/build.sh as the epic says. Keep it out of review_checklist: tests/review_test.sh:355-383 pins that block to five fixed lines. One sentence of a brief may land in place (HLD:233, AGENTS.md:359). Leave hooks/merge-guard.sh alone. If a diff fixture's output changes, add scripts/allow/stage-3/guard-cd-line-prompts.md.

**Done when:**
- tests/plan_epic_test.sh and tests/plan_hld_test.sh each have a check that fails when the ground-rules text lacks the `cd <dir> || exit 1 &&` form.
- tests/fallback_reviewer_test.sh fails when the fallback brief lacks the sentence, and checks it is the same cd sentence guard_rule gives the builder brief.
- tests/review_test.sh's checklist checks stay green, so the sentence is outside review_checklist.
- docs/reference-merging.md names the fallback reviewer's brief and the planning briefs among those that carry the cd form, on a line of its own.
- Each new check goes red with the sentence removed.
