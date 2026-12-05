---
kind: code
status: blocked
epic: port-board-readers
risk: high
port: true
depends_on: [roles-tests-outside, rows-switch, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines]
needs: roles-tests-outside: tests/roles_test.sh drives swarm.sh policy from outside; rows-switch: rewrites bin/lib/reports.sh:178, the line policy-port also edits; this lands after it; board-store and the helper epics (helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines): this epic is planned ahead of them, so every story waits until they land
touches: [internal/policy/policy.go, internal/policy/policy_test.go, cmd/swarm/policy.go, cmd/swarm/policy_test.go, bin/ported/policy, bin/swarm.sh:policy, bin/swarm.sh:step_role, bin/lib/agents.sh:start_agent policy call, bin/lib/build.sh:policy call, bin/lib/lifecycle.sh:policy calls, bin/lib/reports.sh:outcomes_rows call in outcomes_report, docs/reference-models.md:policy location, AGENTS.md:bin/swarm.sh layout line, docs/port/exit-codes.tsv:policy row, tests/diff_fixtures_policy.sh, tests/nopy_list.txt:fx_policy_body line, tests/speed_list.txt:policy_roles line]
estimate_lines: 240
easy: false
---

# swarm.sh policy runs in Go, and bash's in-process policy calls run the binary

risk high: every agent start runs it (start_agent, step_up, restart_fresh, build_story). Uses roles-tests-outside's checks, re-proved here on the Go. Add internal/policy: the role table of bin/swarm.sh:589-621 (19 roles), code-risky taking risky_effort and review-fallback taking fallback_reviewer (default sonnet). An unknown role dies `unknown role '<r>' (<roles>)`. Add cmd/swarm/policy.go and bin/ported/policy. Delete policy(). Its in-process callers run `binary_run policy <role>`: step_role (bin/swarm.sh:641,644), start_agent (agents.sh:682), build.sh:669, lifecycle.sh:857,1349 and the policy call at reports.sh:178, the same line rows-switch rewrites as `outcomes_rows call in outcomes_report`. ROLE_GROUPS, roles() and BUILDER_ROLES stay in bash for the usage text; a Go test pins the role set to the roles the usage text lists, from outside. Docs: docs/reference-models.md:7 and :120 and AGENTS.md:165 say policy() in bin/swarm.sh sets each role; point them at internal/policy. docs/port/exit-codes.tsv:123 names the Go. Grep docs/, commands/ and skills/ for `policy()` and fix every line. Public fixture fx_policy_roles in tests/diff_fixtures_policy.sh: `swarm.sh policy <role>` for every role plus an unknown one, with risky_effort and fallback_reviewer set and unset. Body fixture fx_policy_body runs the binary directly, in the pattern config-port names.

**Done when:**
- bin/swarm.sh has no policy() function. tests/roles_test.sh passes on the Go. `tests/diff_run.sh --base origin/main HEAD` is clean for fx_policy_roles and fx_policy_body. tests/nopy_list.txt has `fx_policy_body python3 awk sed perl` and tests/nopy_test.sh passes. tests/speed_list.txt's `policy_roles` line names fx_policy_roles, and the speed job's rows, status_board and next_board among them, are within bounds. No line in docs/, commands/, skills/ or AGENTS.md names policy() in bin/swarm.sh. The PR body repeats roles-tests-outside's two mutation proofs on the Go, from a worktree copy.
