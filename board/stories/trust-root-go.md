---
kind: code
status: blocked
epic: port-agent-starts
port: true
depends_on: [readers-exit]
needs: the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/trust/root.go, internal/trust/root_test.go, cmd/swarm/trusted.go:_require-trusted root, bin/lib/agents.sh:require_trusted]
estimate_lines: 220
easy: false
---

# require_trusted finds the root in Go, and every bash caller runs the binary for it

No deps in this epic. internal/trust (on main) decides over a root it is given (internal/trust/trust.go:29, cmd/swarm/trusted.go:30), but the root is found in bash: git rev-parse --show-toplevel, the linked worktree's common dir, a submodule, a folder outside git, and the refusal (bin/lib/agents.sh:120-148). Move that into internal/trust as Root over iface.Repo (each git call bounded) and have `_require-trusted` take the cwd and find the root itself, reusing Decide. Bash require_trusted becomes one binary_run line, so start_agent, build_story, review_agent, step-up, restart and the `_trusted` hook (bin/swarm.sh:924) run the one copy (P3). Its die text and the trust prompt line are unchanged.

**Done when:**
- (1) Go tests over trees made in the test: a plain repo, a linked worktree keyed on its main checkout, a submodule, a folder under no git, and an untrusted root refused. (2) tests/binary_dispatch_test.sh, tests/start_cold_shell_test.sh, tests/review_agent_test.sh and tests/env_allowlist_test.sh pass, and tests/diff_run.sh --base <base> HEAD is clean. (3) On a worktree copy without .git, the Go test goes red with a linked worktree keyed on itself and with the submodule read as its parent; the PR quotes the FAIL lines.
