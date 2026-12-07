---
kind: code
status: blocked
epic: port-status
port: true
depends_on: [foundation-exit, port-lead-queue-agents]
needs: the epics this one waits on (foundation-exit, port-lead-queue-agents): this epic is planned ahead of them, so every story waits until they land
touches: [tests/status_section_budget_test.sh:merge.sh source, tests/stacked_test.sh:fm, tests/stacked_test.sh:parents_of check, docs/port/tests.tsv:status_section_budget_test row]
estimate_lines: 110
easy: true
---

# status_section_budget and stacked tests read nothing from bin/lib but what parents_of still needs

Needs no story. P2 step 1, tests only, against the bash: no file under bin/ changes. tests/status_section_budget_test.sh sources bin/lib/merge.sh only for within, to cap a status that ignores the deadline (:31-33): cap it with perl's alarm, as usage-status-tests-outside does in status_time_limit_test.sh. tests/stacked_test.sh's fm (:112-115) sources board.sh for get_fm: read the key from the story file's front matter in the test itself. stacked_test.sh's first parents_of check (:216-218): read its on and left answers from status's Stacked lines (stacked_for, :221) on a board where each parent has moved, and leave only its no-mode answer (every parent, a handover's Merge after) in parents_of, which stacked-parents-switch points at its `_stacked-parents` entry. Set the reach of the status_section_budget_test.sh row in docs/port/tests.tsv as tests/port_tests_list_test.sh reads it; stacked_test.sh's row stays lib until stacked-parents-switch. tests/epic_layout_test.sh is not status's (it tests the conductor layout, :2-3), so this story leaves it and the lead moves its row (contradictions). Keep each check's name.

**Done when:**
- (1) Both files pass on the bash. status_section_budget_test.sh sources no bin/lib/*.sh, and stacked_test.sh sources bin/lib only in parents_of, which it calls for the no-mode answer alone. (2) On a worktree copy without .git: status_section_budget_test.sh goes red with report_due always true (bin/lib/merge.sh); stacked_test.sh's rewritten check goes red when stacked_parents' on mode also returns the left-out parents. The PR quotes the FAIL lines. (3) tests/port_tests_list_test.sh and scripts/select-tests.sh --run pass.
