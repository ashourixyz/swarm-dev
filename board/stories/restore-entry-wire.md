---
kind: code
status: blocked
epic: bash-retired
risk: high
port: true
depends_on: [restore-env-go, restore-runner-adapter, store-start-methods, loop-exit, port-frame]
needs: restore-env-go: RestoreData, DecodeRestore, RestoreEnv and ZdotFiles. restore-runner-adapter: RunAttached, TTYName and OwnDir. store-start-methods: MakePrivateDir, RemoveAll and WritePrivate.; the epics this one waits on (loop-exit, port-frame): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/restore_run.go, tests/restore_entry_test.sh, docs/port/exit-codes.tsv:_restore rows, scripts/test-map.tsv:cmd/swarm/restore_run row]
estimate_lines: 240
easy: false
---

# Go that nothing stores yet: `_restore <data file> claude <arg>...` remakes the ZDOTDIR, rebuilds the environment and runs claude

Needs restore-env-go (RestoreData, DecodeRestore, RestoreEnv, ZdotFiles and the refusal texts) and restore-runner-adapter (Restorer: RunAttached, TTYName, OwnDir); also store-start-methods (port-agent-starts: MakePrivateDir, RemoveAll and WritePrivate). New entry `_restore <data file> claude <arg>...` in new cmd/swarm/restore_run.go; restore-wrapper-go's cmd/swarm/restore.go is not edited. It reads the data file through the store and decodes it. A program word other than claude is refused, exit 2, with nothing started. The ZDOTDIR is made as the .py makes it: made at 0700 when missing, refused unless OwnDir, chmod 0700, each entry removed, .zshenv and .zprofile written through WritePrivate, and refused when anything else is there. Each refusal prints the .py's text and exits 1 before claude starts. Then RestoreEnv with TTYName's answer, and RunAttached; it exits with the child's code, or 128+N on a signal. No caller yet: restore-wrapper-binary stores the command. docs/port/exit-codes.tsv gains the `_restore` rows (the child's code or 128+N, 1 refused, 2 usage). No bin/ported marker: frame-go-wire removed bin/ported/. New tests/restore_entry_test.sh drives the built binary with a stub claude; scripts/test-map.tsv maps cmd/swarm/restore_run*.go to it.

**Done when:**
- (1) New tests/restore_entry_test.sh, with a stub claude that prints its environment, arguments and stdin and exits 7. Over a data file the test writes: `_restore` starts the stub with RestoreEnv's environment, its arguments and stdin, and exits 7; a TERM to `_restore` reaches the stub, which logs it, and `_restore` exits 143; a stray file planted in the ZDOTDIR is gone and only .zshenv and .zprofile remain (0600, the folder 0700); a ZDOTDIR that is a symlink is refused with the .py's text, exit 1, and the stub never starts; a program word other than claude exits 2 and starts nothing; with python3, awk, sed, perl and curl stubs that log and fail first on the restored PATH, none is started (P13). (2) On a worktree copy without .git each break turns a case red, the PR quoting the FAIL lines: the stray-file removal dropped; the OwnDir check dropped; the exit code fixed at 0. (3) gofmt -l . prints nothing; go vet ./..., go test ./... (internal/layers among them) and scripts/select-tests.sh --run pass.
