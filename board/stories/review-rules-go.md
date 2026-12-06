---
kind: code
status: blocked
epic: port-story
port: true
depends_on: [project-rules-go, story-frame-fields, rule-tests-outside, rule-fixtures, frame-report-fields, start-caller-fixtures, readers-exit, port-agent-starts]
needs: project-rules-go: `_rule`'s table. story-frame-fields: SWARMDEV_CAP_ROUND. rule-tests-outside: tests/epic_codex_test.sh driven from outside. rule-fixtures: the review fixtures. frame-report-fields: the findings log's path. start-caller-fixtures: the review-agent fixtures.; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [internal/brief/review_rules.go, internal/brief/review_rules_test.go, bin/lib/build.sh:finding_rule, bin/lib/build.sh:dropped_lines_cmd, bin/lib/build.sh:dropped_lines_rule, tests/binary_dispatch_test.sh:cap round check, docs/port/tests.tsv:tests/epic_codex_test.sh row]
estimate_lines: 200
easy: false
---

# The review brief's own rules are Go, printed through `_rule`

Needs project-rules-go (`_rule`'s table), story-frame-fields (SWARMDEV_CAP_ROUND), rule-tests-outside (epic_codex driven from outside) and rule-fixtures (the review fixtures). Also uses frame-report-fields' findings-log path. finding_rule, dropped_lines_cmd and dropped_lines_rule (bin/lib/build.sh:195-275) go in internal/brief/review_rules.go, text byte for byte, as names in `_rule`'s table registered from that file. finding_rule's round cap comes from the frame's CAP_ROUND and its findings log from frame-report-fields' path, never a new constant. Each bash body becomes one binary_run line for review_brief and review_next. The Go check epic_codex's row names, taken over from port-conduct (contradictions): a Go test fails when finding_rule's text drops a reason or the reviewer it names.

**Done when:**
- (1) The three bodies are one binary_run line each. tests/diff_run.sh --base <base> <head> is clean on rule-fixtures' review fixtures and start-caller-fixtures' review-agent fixtures. (2) A wrapper-fixture test with CAP_ROUND set to 3 shows finding_rule printing round 3. go test ./internal/brief/ has the epic_codex Go check; on a worktree copy without .git it and tests/epic_codex_test.sh go red with the 'deferred when the round cap held' reason dropped, and the wrapper test goes red with the cap written as a literal 2; quoted. (3) tests/review_agent_test.sh, review_handoff_gaps_test.sh, epic_codex_test.sh, go test ./..., the layer checks and scripts/select-tests.sh --run pass.
