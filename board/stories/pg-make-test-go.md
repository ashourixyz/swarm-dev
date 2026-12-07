---
kind: code
status: blocked
epic: port-guard
risk: high
port: true
depends_on: [readers-exit, port-merge, port-upgrade]
needs: the epics this one waits on (readers-exit, port-merge, port-upgrade): this epic is planned ahead of them, so every story waits until they land
touches: [internal/guard/suite.go, internal/guard/suite_test.go, internal/guard/testdata/suite.json]
estimate_lines: 240
easy: false
---

# Go that no hook runs: the guard's shared word readers, its path reader, and its rule on a make test with no TESTS=

Needs no story. risk high: the merge guard. internal/guard/suite.go. The package's one copy of the word readers three rules share: ASSIGNMENT, OPENERS and LEADS (check_cmd, guard and runs_suite read them), and os.path.basename's rule, which gives "" for a trailing slash and for "", where Go's filepath.Base gives the last part and ".". pg-merge-rules-go and pg-loss-rules-go reuse them. at reads a path from a folder. ~ is HOME from the Env lookup, or with HOME unset the user's own home from UserHome(""); ~name is UserHome(name), and a name it does not know leaves the path as written, as expanduser does (codex: dropping ~user would stop refusing an agent's `make -C ~<user>/<checkout> test`); $VAR comes from Env. The wiring fills both lookups (pg-run-go), since a rules package reads no environment and no user database. It gives cannot tell when a $ or a backtick is left, or a relative path meets an unknown folder, and otherwise normpath. runs_suite: assignments and LEADS skipped; WRAPPERS (env, exec, nohup, time, timeout) with their options and values; env's -C and --chdir; timeout's duration, whose \d is \p{Nd}; make's -C, --directory, -C<dir> and --directory=<dir>. The last TESTS= wins and an empty one counts as none. It is true only where Store.IsFile(<folder>/scripts/select-tests.sh). Wave 1 shares the package with six other stories: every test helper and fake this story adds is named for its file, and it uses none from a story it does not depend on. Its fake is suiteStore. Go tests over internal/guard/testdata/suite.json, recorded from the Python with merge_guard_test.sh's make test cases among them, and the ~ cases ~, ~/x with HOME unset, ~pguser/x and ~nosuchuser/x. The recording script stubs pwd.getpwnam and pwd.getpwuid with a fixed table (pguser at /home/pguser), which the Go test's UserHome gives too, so no want holds a machine's home. The PR body carries the recording script verbatim and names the python3 version it ran. Break points: env -C not followed; the first TESTS= winning; timeout's duration read as the command; ~pguser left as written; basename("gh/") giving gh.

**Done when:**
- (1) go test ./internal/guard/ passes, each want as the Python gave it; gofmt -l . prints nothing; go vet ./... and go test ./internal/layers/ pass. (2) The recording script, rerun on the PR's base tree, writes testdata/suite.json byte for byte. (3) On a copy of the package, each break point turns a named case red; the PR quotes the FAIL lines.
