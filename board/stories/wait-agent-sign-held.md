---
kind: code
status: blocked
epic: port-wait-agent
port: true
depends_on: [stall-binary, store-start-methods, bg-running-binary, readers-exit]
needs: stall-binary: internal/stall, which this adds a file to. store-start-methods: internal/dirlock. bg-running-binary: internal/bgtasks' TEST_RUN_STALLS.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/stall/held.go, internal/stall/held_test.go, internal/stall/testdata/held/]
estimate_lines: 260
easy: false
---

# Go that nothing runs yet: sign_held with its lock and incidents, and story_work_time

Uses stall-binary's internal/stall, which gains a file; store-start-methods' internal/dirlock; bg-running-binary's TEST_RUN_STALLS from internal/bgtasks; internal/eventsoutcome (on main). internal/stall/held.go, rule for rule: WorkTime (story_work_time: the newer of the worktree's last commit, `git log -1 --format=%ct`, and the newest lstat mtime of the first STALL_PATHS (300) entries of `git status --porcelain -z --untracked-files=all` under GIT_OPTIONAL_LOCKS=0, a rename's source skipped, a deleted file passed over, empty with neither) and SignHeld (sign_held: refused unless <age> is under TEST_RUN_STALLS times stall_minutes; the worktree from the story's repo; signing's verdict as a func; the commit time in UTC through `git log` under TZ=UTC; under PANE_DIR/<name>.sign.lock taken once with a one-minute stale clear, the newest sign-blocked: or sign-clear: incident read through eventsoutcome and the line logged only on a change; unknown logs nothing and fails). The repo dir, worktree_for and the verdict come in as funcs, which wait-agent-stall-wire fills (base-port's RepoDir, next-epic-reads-go's WorktreeFor, sign-blocked-binary's wiring). git runs through iface.Repo with the bound it is given, filled with wait-agent-call-bounds' WAIT_GIT_SECONDS. Move events_tail_agents_test.sh's sign_held cases (SIGNS_SH, :110-150) into Go tests over the same events.tsv rows, plain and with a key=value tail on every row; wait-agent-stall-wire deletes the bash block. Its files prefix their test doubles with the file's name.

**Done when:**
- (1) Go tests from the bash's recorded outputs: WorkTime with a commit only, an uncommitted edit newer than it, a rename, a deleted file, 301 changed files (the 301st not read), none of either; SignHeld blocked, blocked again (no second line), clear (one sign-clear), clear again (none), blocked after a new commit (a new line), unknown (none, fails), age at the cap (refused), no worktree (refused), the lock fresh and held (no line), the lock at PANE_DIR/<name>.sign.lock exactly, and each of these plain and with a tail on every events.tsv row. (2) On a worktree copy without .git, a test goes red with the STALL_PATHS cap dropped, with the rename's source counted, with the cap compare made `<=`, with the lock path changed and with sign-clear logged after a sign-clear; the PR quotes the FAIL lines. (3) gofmt, go vet, go test ./... and the layer checks pass.
