---
kind: code
status: blocked
epic: port-reconcile
port: true
depends_on: [store-start-methods, readers-exit, port-tell]
needs: store-start-methods: internal/dirlock.; the epics this one waits on (readers-exit, port-tell): this epic is planned ahead of them, so every story waits until they land
touches: [internal/fixmain/write.go, internal/fixmain/write_test.go, internal/fixmain/testdata/write/, docs/port/locks.tsv:Write take site row]
estimate_lines: 300
easy: false
---

# Go that nothing runs yet: fix_main's story, its lock and its lines, in internal/fixmain

Needs store-start-methods' internal/dirlock. New internal/fixmain/write.go, rule for rule from bin/lib/merge.sh:2378-2473: Write(repo, sha, base, red checks, note, target, fixRepo) reads the failed runs' FAIL lines (a func), builds the story's bytes (front matter, the cause for a merge and for wait --lead's run, the runs and logs not read, the fence grown past any run of backticks, the Done when), git-ignores fix-main stories through info/exclude (ignore_fixes), reads the ancestry before the lock, then under fix_lock's lock (.swarm/fix-main.<key>.lock, non [A-Za-z0-9._-] made `-`, STATE_LOCK_WAIT 10 s) re-reads the live reds, writes the story, logs main-red with the whole names, retires, and prints fix-main:, the CI output lines and story:, or bash's failure lines. The FAIL-line read, the live reds, the ancestry and the retire are funcs in its Deps, filled by mainfix-switch, so this waits on no story of this epic. docs/port/locks.tsv gains the Go take site's row for Write. Its unexported package-level names start with its file's stem, so stories sharing the package cannot collide.

**Done when:**
- (1) Go tests cover: the story's bytes for a merge and for a run with no merge, equal to bytes recorded from the bash on main for a merge and for a run (the PR names the command); a log line holding ``` and ````; no Actions run among the red checks; logs not read; a note; a red logged while the logs were read, writing nothing; a story it cannot write; its own story retired at once (story: names the other); the lock held past its wait. (2) Each goes red on a worktree copy without .git with its rule broken; the PR quotes the FAIL lines. (3) tests/port_locks_test.sh passes. gofmt -l . prints nothing; go vet ./... and go test ./... pass, the layer checks included.
- It keeps red-main-story-repo's behaviour (issue 2036): a fix-main story written on a board outside a git repo names its repo, and a second red sha on the same repo joins the open story. That story's tests/merge_main_ci_test.sh cases pass unchanged.
