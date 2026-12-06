---
kind: code
status: blocked
epic: port-agent-starts
risk: high
port: true
depends_on: [agentenv-go, resume-report-outside, start-fixtures, lib-tests-frame, readers-exit]
needs: agentenv-go: internal/agentenv's lists. resume-report-outside: tests/resume_report_test.sh driven from outside. start-fixtures: the story env: fixture. lib-tests-frame: the harness frame it gives.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/agentenv/storyenv.go, internal/agentenv/storyenv_test.go, cmd/swarm/story_env.go, bin/ported/_story-env, bin/ported/_reserved-env, bin/ported/_agent-env-names, bin/lib/agents.sh:story_env, bin/lib/agents.sh:reserved_env, bin/lib/agents.sh:agent_env_names, bin/swarm.sh:agent_env reserved check, tests/env_allowlist_test.sh:agent_env_names harness, tests/diff_fixtures_story_env.sh, tests/speed_list.txt:story_env_body line]
estimate_lines: 290
easy: false
---

# story_env, reserved_env and agent_env_names run in internal/agentenv

Uses agentenv-go's lists, and resume-report-outside's rewrite (start_agent reaches agent_env_names unstubbed in the old harness). Protected. internal/agentenv gains Reserved (reserved_env, bin/lib/agents.sh:448: the lists, HERDR_*, CLAUDECODE, CLAUDE_CODE_*, CLAUDE_PID, BASH_ENV, ENV, DYLD_*, LD_*), StoryEnv (story_env, :420: the one-line list only, a block list refused, the name pattern, reserved names, a name the session lacks, each message as today with the epic or --backlog) and AgentEnvNames (agent_env_names, :466: agent_env's names this session has, a warning for each it lacks, and the Foundry and Bedrock additions). internal/agentenv may not import internal/frontmatter (internal/layers/protected_test.go:16), so the entry in cmd/swarm reads the story's env: and epic: through internal/frontmatter and passes the raw value, the block-list flag and the epic to StoryEnv. Entries `_story-env <story>`, `_reserved-env <name>...` (fails naming the first reserved one) and `_agent-env-names`, with markers. Bash story_env and agent_env_names become binary_run lines, so agent_cmd, build_story, start_conductor, start_agent, restart_resume, upgrade_one, lifecycle.sh's and merge.sh's callers run the one copy. Bash reserved_env goes: bin/swarm.sh's agent_env check (:780-784) runs one `_reserved-env` call over all keys, and only when agent_env is set, so a board without it gains no binary start. tests/env_allowlist_test.sh:424 sources agents.sh to call agent_env_names: that harness gets binary_run's frame as lib-tests-frame gives it, named in the PR. Deletes story_env's awk (P13).

**Done when:**
- (1) tests/env_allowlist_test.sh passes, its closed-list check included, and tests/diff_run.sh is clean on start-fixtures' story env: fixture and on a body fixture tests/diff_fixtures_story_env.sh with agent_env set; tests/speed_list.txt names story_env_body and the speed job is within bounds. (2) Go tests over story files recorded from the bash: a block list at two indents, a list over two lines, a quoted name, a lowercase name, a reserved CLAUDE_CODE_X, a missing name in an epic story and a backlog one; and over agent_env with Foundry on, Bedrock on and neither. (3) On a worktree copy without .git, a Go test goes red with the Bedrock token added without CLAUDE_CODE_USE_BEDROCK, one with a block list read as empty, and one with DYLD_* not reserved; the PR quotes them. (4) internal/layers' protected check passes.
