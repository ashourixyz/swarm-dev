---
kind: code
status: blocked
epic: port-reconcile
port: true
depends_on: [store-start-methods, readers-exit, port-tell]
needs: store-start-methods: internal/dirlock.; the epics this one waits on (readers-exit, port-tell): this epic is planned ahead of them, so every story waits until they land
touches: [internal/fixmain/write.go, internal/fixmain/write_test.go, internal/fixmain/testdata/write/, docs/port/locks.tsv:Write take site row, scripts/allow/stage-3/mainfix-go.md]
estimate_lines: 300
easy: false
---

# Go that nothing runs yet: fix_main's story, its lock and its lines, in internal/fixmain

Needs store-start-methods' internal/dirlock. New internal/fixmain/write.go, rule for rule from bin/lib/merge.sh:1946-2071 (fix_main, fix_lock, ignore_fixes) and :2155-2177 (fix_carry, fix_repo_name): Write(repo, sha, base, red checks, note, target, fixRepo) reads the failed runs' FAIL lines (a func), builds the story's bytes (front matter, the cause for a merge and for wait --lead's run, the runs and logs not read, the fence grown past any run of backticks, the Done when), git-ignores fix-main stories through info/exclude (ignore_fixes), reads the ancestry before the lock, then under fix_lock's lock (.swarm/fix-main.<key>.lock, non [A-Za-z0-9._-] made `-`, STATE_LOCK_WAIT 10 s) re-reads the live reds, writes the story, logs main-red with the whole names, retires, and prints fix-main:, the CI output lines and story:, or bash's failure lines. The FAIL-line read, the live reds, the ancestry, the retire, red-log-go's FixOpen and FixMovable and the delete of a moved story are funcs in its Deps, filled by mainfix-switch, so this waits on no story of this epic. docs/port/locks.tsv gains the Go take site's row for Write. Its unexported package-level names start with its file's stem, so stories sharing the package cannot collide.

Re-read (2026-12-19, reread-port-reconcile, main 19ba193f): fix_main changed. On a board outside its repo, a story with no named repo gets a repo: line (fix_repo_name). When the clone cannot judge the reds by ancestry, the open fix-main story moves into the new one (fix_open): its text goes under `## Also red at <sha>` (fix_carry), and after the main-red line it is read as movable again (fix_movable), deleted, and logged `fix-main retired: moved into fix-main-<sha>`, with a warning in place of the delete when the main-red line did not reach events.tsv, the story was started or held meanwhile, or the delete fails. The lock is freed by state_unlock, and Write takes it with internal/dirlock. internal/fixmain is on main (fixmain.go), with its package doc.

**Done when:**
- (1) Go tests cover: the story's bytes for a merge and for a run with no merge, equal to bytes recorded from the bash on main for a merge and for a run (the PR names the command); a log line holding ``` and ````; no Actions run among the red checks; logs not read; a note; a red logged while the logs were read, writing nothing; a story it cannot write; its own story retired at once (story: names the other); the lock held past its wait. (2) Each goes red on a worktree copy without .git with its rule broken; the PR quotes the FAIL lines. (3) tests/port_locks_test.sh passes. gofmt -l . prints nothing; go vet ./... and go test ./... pass, the layer checks included.
- It keeps red-main-story-repo's behaviour (issue 2036): a fix-main story written on a board outside a git repo names its repo, and a second red sha on the same repo joins the open story. That story's tests/merge_main_ci_test.sh cases pass unchanged.
- Go tests cover: a board outside its repo writing repo: with the project's folder name, and with the red repo's name; a second red with no ancestry moving the open story into the new one, its text carried, with the retired: line and event; each of the three warnings; an open story whose text cannot be read, which stays beside the new one. Each goes red on a worktree copy without .git with its rule broken; the PR quotes the FAIL lines.
