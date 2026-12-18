---
kind: code
status: blocked
epic: port-story
port: true
depends_on: [project-rules-go, rule-fixtures, start-caller-fixtures, readers-exit, port-agent-starts]
needs: project-rules-go: `_rule`'s table. rule-fixtures: the conduct fixtures. start-caller-fixtures: its conduct fixture.; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [internal/brief/conduct_stop.go, internal/brief/conduct_stop_test.go, bin/lib/build.sh:stop_rule, bin/lib/build.sh:fix_running, bin/lib/build.sh:base_stop, bin/lib/build.sh:review_rule]
estimate_lines: 200
easy: false
---

# The conductor's stop and review rules are Go, printed through `_rule`

Needs project-rules-go (`_rule`'s table) and rule-fixtures (the conduct fixtures). stop_rule, fix_running, base_stop and review_rule (bin/lib/build.sh:62-159) go in internal/brief/conduct_stop.go, text byte for byte, as names in `_rule`'s table registered from that file. Each bash body becomes one binary_run line for conduct_brief, conduct_story_mode and conduct_backlog_mode.

**Done when:**
- (1) The four bodies are one binary_run line each. tests/diff_run.sh --base <base> <head> is clean on rule-fixtures' conduct fixtures and start-caller-fixtures' conduct fixture. (2) go test ./internal/brief/ has a case for each branch these rules take. On a worktree copy without .git, a case and its fixture go red with stop_rule's finish: clause dropped; quoted. (3) tests/backlog_test.sh, codex_test.sh, go test ./..., the layer checks and scripts/select-tests.sh --run pass.
- (4) Issue 2032's bash half: review_rule's "goes in your report for the lead" clauses (bin/lib/build.sh:157-163 on main) move to Go byte for byte, with no change of wording. refused-merge-line (lead-loop) makes each refused-merge class show in wait --lead within one poll, so the report-only text stays as it is. A change of who the conductor tells is conductor-lead-note's (after-ports).
- (5) It carries over review_rule (bin/lib/build.sh:91-165), stop_rule, fix_running and base_stop byte for byte as they stand on main at 158a6edc. No PR has rewritten them in place since issues-2032-recheck (https://github.com/ashourixyz/swarm-dev/pull/2165), so (4) is the one carried-over line, and it stays.
