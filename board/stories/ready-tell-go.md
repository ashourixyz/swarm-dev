---
kind: code
status: blocked
epic: port-reconcile
port: true
depends_on: [readers-exit, port-tell]
needs: none; the epics this one waits on (readers-exit, port-tell): this epic is planned ahead of them, so every story waits until they land
touches: [internal/conductornote/ready.go, internal/conductornote/ready_test.go]
estimate_lines: 290
easy: false
---

# Go that nothing runs yet: what a board PR made ready, and the notes and starts that follow, in internal/conductornote

Needs nothing from this epic: Note (conductor-note-port), HasUpstream (reconcile-build-go) and the reconcile run are funcs in its Deps, filled by merge-calls-swap. It takes port-next's board_ready, plannable_epics, epic_built, epic_has_stories, running_conductors, conduct_epic and conduct_ready --say as funcs (the lead names the slugs, contradictions). New internal/conductornote/ready.go, rule for rule from bin/lib/merge.sh:2072-2098 and :2226-2312: AtRev and LiveAt (a board file's key at a commit, through the repo interface); ReadyTell: no upstream said; reconcile run as a func with a die file of its own, its failure logged as `reconcile - <why>` and noted to every running conductor; a checkout without the merge commit said; the board files the PR made live (live at the merge commit, not at the board it merged onto); the new ready stories per group noted; `<url> made no story ready`; an epic made active with no stories, its three lines; then conduct_ready --say. comm, sort and awk go (P13). Its unexported package-level names start with its file's stem, so stories sharing the package cannot collide.

**Done when:**
- (1) Go tests on a fixture repo and board cover: no upstream; reconcile failing with and without a die line, each running conductor noted; the merge commit not pulled; a story made live, one already live at the base, one another PR readied, and an epic's stories; no new story; an epic with no stories, a built one and a plannable one; conduct_ready called with the new groups. (2) Each goes red on a worktree copy without .git with its rule broken; the PR quotes the FAIL lines. (3) Go testdata holds outputs recorded by running the bash on main over the same cases (the PR names the command that recorded them), and the Go tests match them, so no fixture story of this epic is needed first. gofmt -l . prints nothing; go vet ./... and go test ./... pass, the layer checks included.
