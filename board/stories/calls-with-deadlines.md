---
kind: code
status: blocked
epic: port-conduct
fix: true
depends_on: [start-agent-go, require-checks-go, lead-session-go, workspaces-go, start-fixtures, readers-exit, port-story, port-merge]
needs: start-agent-go: the Go agent entry. require-checks-go: Versions.ClaudeAgents, bounded. lead-session-go: AgentRunner.ListAgents, bounded. workspaces-go: Workspaces.WorkspaceList, bounded. start-fixtures: the herdr and claude stubs.; the epics this one waits on (readers-exit, port-story): this epic is planned ahead of them, so every story waits until they land
touches: [board/stories/calls-with-deadlines.md, internal/layers/deadline_test.go:deadline programs, internal/layers/testdata/:claude start fixture, tests/start_deadlines_test.sh, AGENTS.md:deadline sentence in Go layers, docs/port/tests.tsv:tests/timeouts_test.sh row, scripts/test-map.tsv:tests/start_deadlines_test.sh row]
estimate_lines: 180
easy: false
---

# A hung claude agents, herdr agent list or herdr workspace list ends within its bound, and the Go deadline check covers claude

Uses start-agent-go's Go `swarm.sh agent`, require-checks-go's bounded Versions.ClaudeAgents (require_listed's `claude agents --json`), lead-session-go's bounded AgentRunner.ListAgents, workspaces-go's bounded WorkspaceList (a lead start reads it), and start-fixtures' stubs. The story file is rewritten (P7): epic port-conduct, fix: true, Go touches, no 'Python rewrite' text, and its poll_while and release_stage parts moved to codex-stop-grace and release-calls-in-budget. The Go deadline check is the agreed home of tests/timeouts_test.sh's list (docs/port/tests.tsv's tests/timeouts_test.sh row): add claude to internal/layers' deadline programs, so a Go start of claude without a context deadline fails, as gh, herdr and curl do; that row's go_check and AGENTS.md's Go layers deadline sentence name claude too. New tests/start_deadlines_test.sh drives `swarm.sh agent` from outside with one hung stub at a time (claude agents --json, herdr agent list, herdr workspace list for a lead start). Each stub ends with `exec sleep 600`, so the process the context kills is the stub itself: exec.CommandContext kills only the direct child (internal/adapter/gh/gh.go:40), and no story adds a group kill for these calls. scripts/test-map.tsv maps the new test to the three adapters' files. Bash still has about 30 unbounded `herdr agent list` sites, each in a command another epic ports: they are left to those ports (contradictions).

**Done when:**
- (1) tests/start_deadlines_test.sh: each of the three hung stubs makes `swarm.sh agent` exit non-zero within its bound plus 5 s, and the stub's pid is gone afterwards. (2) On a worktree copy without .git, each case goes red with its adapter method's context.WithTimeout removed, and internal/layers' deadline check goes red on a fixture that starts claude with no deadline; the PR quotes the FAIL lines. (3) AGENTS.md's deadline sentence and docs/port/tests.tsv's timeouts row name claude; any other doc line that states these calls are unbounded is corrected, or the PR says Docs: none with the reason. (4) go test ./internal/layers/ and scripts/select-tests.sh --run pass.
