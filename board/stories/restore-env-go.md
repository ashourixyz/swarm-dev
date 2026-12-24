---
kind: code
status: blocked
epic: bash-retired
risk: high
port: true
depends_on: [restore-wrapper-go, agentenv-go, loop-exit, port-frame]
needs: restore-wrapper-go: Keep and RestoreText, the wrapper whose answers it records. agentenv-go: the lists, ZDOT values and names.go constants.; the epics this one waits on (loop-exit, port-frame): this epic is planned ahead of them, so every story waits until they land
touches: [internal/agentenv/restore_env.go, internal/agentenv/restore_env_test.go, internal/agentenv/testdata/restore_env.json]
estimate_lines: 260
easy: false
---

# Go that nothing runs yet: the restore's environment and ZDOTDIR rules and its data file, in internal/agentenv

Needs restore-wrapper-go (port-agent-starts: Keep and RestoreText, the wrapper whose rules this ports and whose answers it records) and agentenv-go (port-agent-starts: the lists, ZDOT values and names.go constants). Protected (internal/agentenv, the agents' environment): the user merges it. Before it execs claude, the .py that RestoreText writes (restoreTemplate, internal/agentenv/restore.go:46-90, put together by RestoreText :104-125; restore-wrapper-go moved it out of bin/lib/agents.sh's resume_file, #2360) makes the ZDOTDIR afresh and builds the environment. Port each rule as a pure function, with no caller yet (restore-entry-wire wires it). (a) RestoreData: the values the .py bakes in (the kept names, the prefixes, the pane names, SWARM_PROJECT, SWARM_RESUME, SHELL, ZDOTDIR, the .zshenv and .zprofile texts, SWARM_GH_CALLER, SWARM_GH_LOG, the gh-shim folder), with EncodeRestore and DecodeRestore: JSON holding no code, a missing or unknown key refused. (b) RestoreEnv(environ, data, tty): keep a name in the kept set or with a kept prefix; set the saved values; the gh-shim folder first on PATH, joined as the .py joins it when PATH is empty; drop SWARM_GH_VIA and SWARM_RUN_TIMED; GPG_TTY the tty name when there is one; drop each pane name whose value is empty. (c) ZdotFiles(data): .zshenv and .zprofile, each text plus a newline, and the .py's two refusal texts (`swarm: <z> is not a folder of this user's, so the agent is not restored`; `swarm: <z> holds more than its two files, so the agent is not restored`). New files internal/agentenv/restore_env.go and restore_env_test.go, so restore-wrapper-go's restore.go is not edited. Record the .py's answers once at the base into internal/agentenv/testdata/restore_env.json: RestoreText's wrapper, run by python3 with a stub program that prints its environment, over each case. The Go must equal them, so the test needs no Python once restore-wrapper-binary removes RestoreText. Protected-package imports stay within each other, iface, clock and the standard library.

**Done when:**
- (1) go test ./internal/agentenv/ passes, RestoreEnv equal to the recorded .py answer for each case: a name outside Keep dropped, a kept prefix kept, a saved value over the pane's own, an empty PATH, an empty pane name dropped, SWARM_GH_VIA and SWARM_RUN_TIMED dropped, GPG_TTY with and without a tty, a value with both quote kinds, a newline and a non-ASCII letter. (2) DecodeRestore refuses a missing key, an unknown key and a file that is not JSON, and EncodeRestore then DecodeRestore gives back every value. (3) On a worktree copy without .git each break turns a case red, the PR quoting the FAIL lines: the prefix rule dropped; SWARM_GH_VIA kept; the gh-shim folder put last on PATH; an empty pane name kept; a missing key accepted. (4) gofmt -l . prints nothing; go vet ./..., go test ./internal/layers/ (the protected check among them) and scripts/select-tests.sh --run pass.
