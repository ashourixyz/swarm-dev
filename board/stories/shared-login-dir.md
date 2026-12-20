---
kind: code
status: ready
epic: shared-pr-read
fix: true
risk: high
depends_on: []
touches: [internal/watch/shared.go, internal/watch/shared_test.go, cmd/swarm/gh_env.go:ghEnvShared, cmd/swarm/gh_env_test.go:ghEnvShared cases, cmd/swarm/main_test.go:TestMain, tests/test_helpers.sh:SWARM_WORKFLOW_CACHE export, tests/diff_run.sh:SWARM_WORKFLOW_CACHE exports, tests/speed_run.sh:SWARM_WORKFLOW_CACHE exports, docs/port/swarm-names.tsv:SWARM_SHARED_CACHE row, AGENTS.md:§ Working on this repository test_helpers paragraph]
estimate_lines: 230
easy: false
---

# The machine-wide folder for one gh host, login and config, private to its user

This story needs nothing from another story. risk: high, as it reads gh's hosts.yml, which can hold a token.

Add internal/watch/shared.go with `SharedDir(root, host, config string, hosts []byte) string`.
It gives `root/<host>/<login>-<c>`, where `<c>` is the first 12 hex characters of the sha256 of the resolved gh config folder's path.
So one login under two config folders, which may hold two tokens with different grants, shares nothing.
- The host is lowercased, as gh does, and must be lowercase DNS labels, `^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*$`, so `.`, `..` and a leading dot give "".
- The login is the value of the one `    user: ` line, four spaces in, inside hosts.yml's `<host>:` block, and must match `^[A-Za-z0-9][A-Za-z0-9-]*$`.
- It reads no other key. hosts.yml can hold an `oauth_token` line beside `user:` when gh has no keyring, which is common on Linux. That line's value appears in no return, error, log or file.
- It gives "" when root is "", the block or the `user:` line is missing, or the host or login fails its check.

cmd/swarm/gh_env.go: ghEnvShared gives the folder, and makes it.
- Its root is SWARM_SHARED_CACHE when set. When unset, it is `$HOME/.swarm/poll-cache`, beside the make-test cap files in `~/.swarm`. Set empty, it is off.
- It is "" whenever GH_TOKEN, GITHUB_TOKEN, GH_ENTERPRISE_TOKEN or GITHUB_ENTERPRISE_TOKEN is set and not empty, as the login is then the token's. It reads only their presence, never their values.
- The host is GH_HOST, else github.com. hosts.yml is read through the store from GH_CONFIG_DIR, else `$XDG_CONFIG_HOME/gh`, else `$HOME/.config/gh`, gh's own order. No gh call and no process, so the speed job counts no new start.
- MakePrivateDir (internal/iface/iface.go:248-252) makes no parents, so on a fresh machine with no `$HOME/.swarm` it first makes `$HOME/.swarm` the same way. An existing `$HOME/.swarm` is left at its mode, as the test-cap files share it, but must be the caller's own.
- It then makes each level from root down with MakePrivateDir, at 0700. It gives "" when one of those levels exists but is not the caller's own or is wider than 0700, as the workflow-file cache refuses one (internal/merge/wfcache.go).
Nothing calls ghEnvShared yet.

The tests never touch the real `$HOME`: tests/test_helpers.sh and cmd/swarm's TestMain set SWARM_SHARED_CACHE empty, beside SWARM_WORKFLOW_CACHE (tests/test_helpers.sh:40-44, cmd/swarm/main_test.go:20-35).
tests/diff_run.sh (:591, :919) and tests/speed_run.sh (:230, :264) export `SWARM_SHARED_CACHE=` beside `SWARM_WORKFLOW_CACHE=`, so a fixture whose FX_ENV sets GH_CONFIG_DIR still writes nothing under the runner's home.
docs/port/swarm-names.tsv gains `SWARM_SHARED_CACHE setting cmd/swarm/gh_env.go`, kind setting as SWARM_WORKFLOW_CACHE's is (:141), since the docs give it as the off switch.
AGENTS.md's test_helpers paragraph gains one line for SWARM_SHARED_CACHE, after the SWARM_WORKFLOW_CACHE one.

**Done when:**
- internal/watch/shared_test.go: a well-formed hosts.yml gives `root/<host>/<login>-<c>`. Each of these gives "": no `user:` line; only another host's block; a host of `.`, `..`, `.x` or `a/b`; a login holding `/`, `..` or a space; root "". An uppercase GH_HOST reads the lowercase block.
- A block with both `oauth_token: secret-value` and `user: tester` gives the folder, and `secret-value` appears in no return or error of the package's functions.
- Two config paths with the same login give two different folders.
- cmd/swarm/gh_env_test.go: each of the four token names set gives ""; SWARM_SHARED_CACHE empty gives ""; unset, with a fresh HOME that holds no `.swarm`, the folder is made under it; with a HOME whose `.swarm` is at 0755, it is made too. Each level is made at 0700 with the umask at 022. A level at 0755, or one whose owner the store reports as another user, gives "".
- tests/port_swarm_names_test.sh passes with the new row, and with test_helpers.sh's new line removed, a check the PR names goes red.
- Each case fails with its rule broken, in a worktree copy without .git, and the PR quotes the FAIL lines. go test ./... and the layer checks pass.
