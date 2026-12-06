---
kind: code
status: blocked
epic: port-agent-starts
port: true
depends_on: [lead-session-go, resume-report-outside, readers-exit]
needs: lead-session-go: panes.SessionForPane and AgentRunner.ListAgents. resume-report-outside: tests/resume_report_test.sh driven from outside.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/iface/versions.go, internal/adapter/herdr/versions.go, internal/adapter/herdr/versions_test.go, internal/startcheck/startcheck.go, internal/startcheck/startcheck_test.go, cmd/swarm/startcheck.go, bin/ported/_require-claude, bin/ported/_require-herdr-version, bin/lib/agents.sh:require_claude, bin/lib/agents.sh:version_at_least, bin/lib/agents.sh:require_herdr_version, bin/lib/agents.sh:require_listed, docs/port/sites.tsv:version_at_least row, docs/port/sites.tsv:require_listed row, tests/diff_fixtures_versions.sh, tests/nopy_list.txt:versions_body line, scripts/test-map.tsv:internal/startcheck row]
estimate_lines: 270
easy: false
---

# The Claude Code and herdr version checks run in Go

Uses lead-session-go's panes.SessionForPane and AgentRunner.ListAgents, and resume-report-outside's rewrite (start_agent reaches require_herdr_version unstubbed in the old harness). New file internal/iface/versions.go: interface Versions (HerdrVersion, ClaudeVersion, ClaudeAgents, each bounded), on herdr.Runner in internal/adapter/herdr/versions.go; the package comment says the adapter also runs claude. Rules package internal/startcheck: AtLeast (version_at_least, bin/lib/agents.sh:165), RequireClaude with RequireListed (:150-213, every die text unchanged), RequireHerdrVersion (:180). Entries `_require-claude [min]` and `_require-herdr-version`, with markers. Bash require_claude and require_herdr_version become wrappers that keep CLAUDE_CHECKED and HERDR_CHECKED in bash, so a run checks once; build_story, review_agent, restart_resume and lifecycle.sh:5954 call them unchanged. Deletes the inline Python of version_at_least and require_listed (P13), with their sites.tsv rows. calls-with-deadlines (port-conduct) keeps bash claude_agents; this does not touch it.

**Done when:**
- (1) tests/config_test.sh's require_claude cases, the claude version cases in tests/events_test.sh and tests/resume_report_test.sh pass. (2) tests/diff_run.sh is clean on a new body fixture tests/diff_fixtures_versions.sh (old claude, missing claude, a warning line before the version, a session missing from the list, a list that is not JSON, herdr 0.9.1) and tests/nopy_test.sh passes with `versions_body python3 awk sed perl`. (3) On a worktree copy without .git, the fixture differs with AtLeast comparing as strings; the PR quotes it.
