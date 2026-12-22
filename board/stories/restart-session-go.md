---
kind: code
status: blocked
epic: port-step-up
port: true
depends_on: [tell-arms, tell-deliver-go, tell-wire, tell-switch, frame-start-fields, restart-took-binary, nopy-expect, readers-exit, port-story, port-close]
needs: tell-arms: the `_restart-session` arm this replaces; tell-deliver-go, tell-wire and tell-switch: cmd/swarm/tell.go's RestartSession fill, live; frame-start-fields: RESUME_DIR; restart-took-binary: tests/diff_fixtures_restart.sh; nopy-expect: FX_EXPECT; the epics this one waits on (readers-exit, port-story, port-close): this epic is planned ahead of them, so every story waits until they land
touches: [internal/restart/session.go, internal/restart/session_test.go, cmd/swarm/restart_session.go, bin/ported/_restart-session, bin/lib/lifecycle.sh:restart_session, bin/swarm.sh:_restart-session arm, cmd/swarm/tell.go:RestartSession fill, cmd/swarm/tell.go:between, cmd/swarm/tell_check.go:tellCheckRestartSession, tests/diff_fixtures_restart_session.sh, tests/nopy_list.txt:restart_session_body line, tests/speed_list.txt:restart_session_body line, docs/port/exit-codes.tsv:_restart-session rows, scripts/test-map.tsv:internal/restart session and cmd/swarm/restart_session rows]
estimate_lines: 160
easy: false
---

# The session a resume command names is Go, and bash's restart_session runs the binary

Needs tell-arms' `_restart-session` arm, which this replaces; tell-deliver-go's RestartSession fill in cmd/swarm/tell.go, live after tell-wire and tell-switch; frame-start-fields' RESUME_DIR; nopy-expect. tests/tell_arms_test.sh covers the arm. New rules package internal/restart, session.go: Session (restart_session, bin/lib/lifecycle.sh:512-518): the --resume id from RESUME_DIR/<session>.argv when the file has resume_file's shape (six lines or more: `python3 -I`, the .py beside it, `claude --resume`, an id of letters, digits and dashes), else fail. Entry `_restart-session <session>` in cmd/swarm/restart_session.go, with its marker, in place of the dispatch arm; it stays read-only through bin/readonly/_restart-session, where tell-arms put it. tell.go's RestartSession fill (cmd/swarm/tell.go:568-574), tell.go's between (:285-290) and tell_check.go's tellCheckRestartSession (cmd/swarm/tell_check.go:242-250) call restart.Session. Bash restart_session becomes one binary_run line for restart_build and recorded_current (P3). Body fixture fx_restart_session_body in a new tests/diff_fixtures_restart_session.sh. Its nopy line names python3, awk, sed, perl and curl, and its name goes on tests/speed_list.txt.

Re-read (2026-12-22, reread-port-step-up, main 8c4f22409): herdr_idle has left bash, and two more Go sites bridge `_restart-session` since the plan: tell.go's between and tell_check.go's tellCheckRestartSession, each recorded_current's `restart_session <rec> 2>/dev/null || cur=<rec>`. All three Go callers move to restart.Session, so the arm can go.

**Done when:**
- (1) go test ./internal/restart/ passes with Session's cases recorded from the bash: resume_file's shape, and four broken ones (too short, another program, another .py, an id with a slash). (2) tests/tell_arms_test.sh and restart_test.sh pass; tests/diff_run.sh --base <base> <head> is clean on tests/diff_fixtures_restart.sh and fx_restart_session_body; tests/nopy_test.sh passes with the new line; the speed job's log has its row within its bounds. (3) On a worktree copy without .git each goes red: an id with a slash taken, the .py path not checked. The PR quotes the FAIL lines. (4) restart_session is one binary_run line, and bin/swarm.sh has no `_restart-session` arm. gofmt -l . prints nothing; go vet ./..., go test ./... (internal/layers included) and scripts/select-tests.sh --run pass.
- No Go code bridges `_restart-session` any more (git grep finds it under cmd/swarm only in restart_session.go's entry): tell.go's two reads and tell_check.go's read call restart.Session in process.
