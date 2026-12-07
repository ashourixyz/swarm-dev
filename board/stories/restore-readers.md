---
kind: code
status: blocked
epic: bash-retired
risk: high
fix: true
depends_on: [restore-env-go, restart-session-go, agent-projects-go, loop-exit, port-frame]
needs: restore-env-go: DecodeRestore. restart-session-go: internal/restart's Session. agent-projects-go: internal/release's AgentProjects.; the epics this one waits on (loop-exit, port-frame): this epic is planned ahead of them, so every story waits until they land
touches: [internal/restart/session.go:Session, internal/restart/session_test.go:binary form cases, internal/release/agents.go:AgentProjects, internal/release/agents_test.go:restore data cases, internal/release/testdata/agents.json:restore data cases]
estimate_lines: 180
easy: false
---

# restart and the release path read a restored agent's command in the binary's form as well as python3's

Needs restore-env-go (DecodeRestore, for SWARM_PROJECT from the data file); also restart-session-go (port-step-up: internal/restart's Session) and agent-projects-go (port-release: internal/release's AgentProjects, protected). fix: true: each reader accepts a form nothing writes until restore-wrapper-binary. So a pane stored either way is read, and a rollback to the patch that carries this still reads both (contradictions). (a) restart.Session also takes `<binary> _restore <RESUME_DIR>/<session>.restore claude --resume <id> ...`: the binary an absolute path, the data file beside the .argv, the id of letters, digits and dashes. It keeps the python3 shape. (b) AgentProjects reads SWARM_PROJECT from <RESUME_DIR>/<session>.restore through DecodeRestore when that file exists, and from the .py as today when it does not. A data file that does not decode counts as the .py's bad literal does. internal/release may import internal/agentenv: both are protected. Each Go test keeps every old-form case. Protected: the user merges it.

**Done when:**
- (1) go test ./internal/restart/ ./internal/release/ passes with new cases: Session gives the id for the new form; it refuses one with another entry word, a data file not beside the .argv, or an id with a slash; it still gives the id for the old form. AgentProjects reads SWARM_PROJECT from a .restore, prefers it over a .py, and still reads a .py alone. (2) On a worktree copy without .git each break turns a case red, the PR quoting the FAIL lines: Session's data-file check dropped; the .py read removed; the .restore read removed. (3) tests/restart_test.sh and tests/upgrade_test.sh pass; gofmt -l . prints nothing; go vet ./..., go test ./internal/layers/ (the protected check among them) and scripts/select-tests.sh --run pass.
