---
kind: code
status: blocked
epic: port-agent-starts
port: true
depends_on: [resume-report-outside, start-fixtures, readers-exit]
needs: resume-report-outside: tests/resume_report_test.sh driven from outside. start-fixtures: the planner fixture.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/codexstart/codexstart.go, internal/codexstart/codexstart_test.go, cmd/swarm/codexstart.go, bin/ported/_codex-out-dir, bin/ported/_plan-mark, bin/ported/_codex-distrusts, bin/lib/agents.sh:plan_mark, bin/lib/agents.sh:codex_distrusts, bin/lib/agents.sh:codex_out_dir, scripts/test-map.tsv:internal/codexstart row]
estimate_lines: 200
easy: false
---

# codex_out_dir, plan_mark and codex_distrusts run in Go

Uses resume-report-outside's rewrite (start_agent reaches plan_mark and codex_out_dir unstubbed in the old harness) and start-fixtures' planner fixture. Rules package internal/codexstart over iface.Store: OutDir (codex_out_dir, bin/lib/agents.sh:856: scope-<epic> and plan-<hld>), Mark (plan_mark, :835: the started/<name> mark, its stderr line when it cannot be written) and Distrusts (codex_distrusts, :847: [projects."<root>"] with trust_level = "untrusted" in config.toml). Entries `_codex-out-dir <project> <tab>`, `_plan-mark <project> <tab> <name>` and `_codex-distrusts <config> <root>`, with markers; the three bash functions become binary_run lines, and start_agent's body is unchanged. Their only caller is start_agent, so start-agent-go deletes the three wrappers, entries and markers and calls the Go in-process. Deletes codex_distrusts' awk (P13). tests/plan_lines_test.sh covers the marks.

**Done when:**
- (1) Go tests over config.toml cases recorded from the bash: the section with spaces, a trusted root, another root's section, trust_level in a later section. (2) tests/plan_lines_test.sh and tests/resume_report_test.sh pass, and tests/diff_run.sh is clean on start-fixtures' planner fixture. (3) On a worktree copy without .git, a Go test goes red with Distrusts matching any section; the PR quotes it.
