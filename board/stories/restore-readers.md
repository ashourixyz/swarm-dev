---
kind: code
status: blocked
epic: bash-retired
risk: high
fix: true
depends_on: [restore-env-go, restart-session-go, agent-projects-go, loop-exit, port-frame]
needs: restore-env-go: DecodeRestore. restart-session-go: internal/restart's Session. agent-projects-go: internal/release's AgentProjects.; the epics this one waits on (loop-exit, port-frame): this epic is planned ahead of them, so every story waits until they land
touches: [internal/restart/session.go:Session, internal/restart/session_test.go:binary form cases, internal/upgradeclosed/closed.go:resumed, internal/upgradeclosed/closed_test.go:binary form cases, internal/release/agents.go:AgentProjects, internal/release/agents_test.go:restore data cases, internal/release/testdata/agents.json:restore data cases]
estimate_lines: 180
easy: false
---

# restart and the release path read a restored agent's command in the binary's form as well as python3's

Needs restore-env-go (DecodeRestore, for SWARM_PROJECT from the data file); also restart-session-go (port-step-up: internal/restart's Session) and agent-projects-go (port-release: internal/release's AgentProjects, protected). fix: true: each reader accepts a form nothing writes until restore-wrapper-binary. So a pane stored either way is read, and a rollback to the patch that carries this still reads both (contradictions). (a) restart.Session also takes `<binary> _restore <RESUME_DIR>/<session>.restore claude --resume <id> ...`: the binary an absolute path, the data file beside the .argv, the id of letters, digits and dashes. It keeps the python3 shape. (b) AgentProjects reads SWARM_PROJECT from <RESUME_DIR>/<session>.restore through DecodeRestore when that file exists, and from the .py as today when it does not. A data file that does not decode counts as the .py's bad literal does. internal/release may import internal/agentenv: both are protected. Each Go test keeps every old-form case. Protected: the user merges it.

Re-read (2026-12-24, reread-bash-retired, main 07122aafa): a third reader of the stored command. internal/upgradeclosed's resumed (closed.go:213-232, #1724) is restart_session's rule a second time: upgrade's closed check takes the session a /clear moved agents.tsv's to from <rec>.argv, only in the python3 shape (its constants :39-51). It reads the new form as restart.Session does, keeping the old shape, and a resumed that misses it would leave a /clear'd agent herdr lost with no session in upgrade's check. upg-state-go (port-upgrade) reuses its sid (closed.go:198-211), which calls resumed; that part is upstream through loop-exit. restart.Session is internal/restart/session.go:31-45 and AgentProjects internal/release/agents.go:80, its .py read agentsWrapper :255.

**Done when:**
- (1) go test ./internal/restart/ ./internal/release/ passes with new cases: Session gives the id for the new form; it refuses one with another entry word, a data file not beside the .argv, or an id with a slash; it still gives the id for the old form. AgentProjects reads SWARM_PROJECT from a .restore, prefers it over a .py, and still reads a .py alone. (2) On a worktree copy without .git each break turns a case red, the PR quoting the FAIL lines: Session's data-file check dropped; the .py read removed; the .restore read removed. (3) tests/restart_test.sh and tests/upgrade_test.sh pass; gofmt -l . prints nothing; go vet ./..., go test ./internal/layers/ (the protected check among them) and scripts/select-tests.sh --run pass.
- go test ./internal/upgradeclosed/ passes with new cases: resumed gives the session for the new form, refuses one whose data file is not beside the .argv or whose id has a slash, and still gives it for the old form. On a worktree copy without .git, resumed's new-form read removed turns a case red; the PR quotes the FAIL line.
