---
kind: code
status: blocked
epic: port-agent-starts
risk: high
port: true
depends_on: [agentenv-go, resume-report-outside, start-fixtures, readers-exit]
needs: agentenv-go: names.go's SWARM_AGENT constant and the SWARM_AGENT row. resume-report-outside: tests/resume_report_test.sh driven from outside. start-fixtures: the claude, codex and planner fixtures.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/agentenv/args.go, internal/agentenv/args_test.go, cmd/swarm/agent_args.go, bin/ported/_agent-args, bin/lib/agents.sh:start_agent claude and codex args, docs/port/sites.tsv:start_agent uuid and settings rows, docs/port/swarm-names.tsv:SWARM_AGENT row]
estimate_lines: 270
easy: false
---

# A claude agent's flags, --settings and resume command, and a codex agent's sandbox, are built in internal/agentenv

Uses agentenv-go's names.go constants (SWARM_AGENT), resume-report-outside's outside checks, and start-fixtures' claude and codex fixtures. Protected: the --settings env carries SWARM_AGENT, which tells hooks/merge-guard.sh a session is an agent's, and the deny list is the guard's other input, so the user merges this PR. internal/agentenv/args.go gains ClaudeFlags (bin/lib/agents.sh:697-713: --model, --effort, --permission-mode auto, --disallowedTools with `Bash(gh pr merge:*)` and, for review-fallback, Edit, Write, NotebookEdit and git commit and push; --settings as compact JSON, Python's separators, with SWARM_AGENT and, for a builder role with builder_subagent_model set, the subagent model and its _FORCE), ResumeArgv (python3 -I <resume-dir>/<session>.py claude --resume <session> <flags>) and CodexArgs (:766-783: read-only, or workspace-write rooted at the tab's output dir; the trust -c override for a root with no quote, backslash or control character that codex's config does not mark untrusted; hooks off, the effort, no update check), pure over its inputs. The session id is minted in the wiring (cmd/swarm), not in a rules package. Entry `_agent-args claude <name> <role> <model> <effort>` prints the session id, the flags and the resume argv, one per line in marked sections; `_agent-args codex <effort> <out-dir> <root> <distrusted>` prints the codex args. Bash start_agent's claude and codex arms read them in place of the uuid and settings python3 (P13) and their own arrays; its codex arm keeps calling codex_out_dir and codex_distrusts and passes their answers. start_agent:700 was bin/lib/agents.sh's only SWARM_AGENT, so the SWARM_AGENT row (agentenv-go's) drops bin/lib/agents.sh. `_agent-args` has only start_agent as caller: start-agent-go deletes it. risk high: the guard's inputs on every start.

**Done when:**
- (1) Go tests: the deny list for a builder and for review-fallback, the subagent model only for a builder role with the setting, the --settings JSON byte for byte against the bash's recorded output, a codex planner's workspace-write and trust override, an untrusted root and a root with a quote getting no override. (2) tests/resume_report_test.sh, tests/codex_retry_test.sh, tests/fallback_reviewer_test.sh and tests/port_swarm_names_test.sh pass, and tests/diff_run.sh is clean on start-fixtures' claude, codex and planner fixtures. (3) On a worktree copy without .git, a fixture differs with `Bash(gh pr merge:*)` dropped, with SWARM_AGENT dropped from --settings, and with the planner left read-only; the PR quotes them. (4) internal/layers' protected check passes.
