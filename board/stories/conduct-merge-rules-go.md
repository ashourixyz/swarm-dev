---
kind: code
status: blocked
epic: port-story
port: true
depends_on: [project-rules-go, rule-tests-outside, rule-fixtures, start-caller-fixtures, readers-exit, port-agent-starts]
needs: project-rules-go: `_rule`'s table. rule-tests-outside: tests/pr_removes_story_test.sh driven from outside. rule-fixtures: the conduct fixtures. start-caller-fixtures: its conduct fixture.; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [internal/brief/conduct_merge.go, internal/brief/conduct_merge_test.go, bin/lib/build.sh:conduct_merge_rule, bin/lib/build.sh:merge_note_rule, bin/lib/build.sh:fix_main_rule, bin/lib/build.sh:startable_rule, bin/lib/build.sh:costs_wait_rule, bin/lib/build.sh:held_ready_rule, bin/lib/build.sh:stacked_start_rule, docs/port/tests.tsv:tests/pr_removes_story_test.sh row]
estimate_lines: 260
easy: false
---

# The conductor's merge, start and hold rules are Go, printed through `_rule`

Needs project-rules-go (`_rule`'s table), rule-tests-outside (pr_removes_story driven from outside) and rule-fixtures (the conduct fixtures). conduct_merge_rule, merge_note_rule, fix_main_rule, startable_rule, costs_wait_rule, held_ready_rule and stacked_start_rule (bin/lib/build.sh:277-393) go in internal/brief/conduct_merge.go, text byte for byte, as names in `_rule`'s table registered from that file. Each bash body becomes one binary_run line for conduct_brief, conduct_story_mode, conduct_backlog_mode and stacked_rule. The Go check pr_removes_story's row names, taken over from port-conduct (contradictions): a Go test checks the conductor brief's epic-end lines.

**Done when:**
- (1) The seven bodies are one binary_run line each. tests/diff_run.sh --base <base> <head> is clean on rule-fixtures' conduct fixtures and start-caller-fixtures' conduct fixture. (2) go test ./internal/brief/ has a case for each branch, and the pr_removes_story Go check. On a worktree copy without .git, a case and its fixture go red with startable_rule's held clause dropped and with conduct_merge_rule's merge = human branch given for agent, and tests/pr_removes_story_test.sh goes red with the epic-end sentence dropped; quoted. (3) tests/backlog_test.sh, pr_removes_story_test.sh, go test ./..., the layer checks and scripts/select-tests.sh --run pass.
