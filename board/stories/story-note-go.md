---
kind: code
status: blocked
epic: port-reconcile
port: true
depends_on: [graph-switch, list-readers-switch, readers-exit, port-tell]
needs: graph-switch: open_deps. list-readers-switch: story_deps.; the epics this one waits on (readers-exit, port-tell): this epic is planned ahead of them, so every story waits until they land
touches: [internal/conductornote/story.go, internal/conductornote/story_test.go, internal/conductornote/testdata/story/]
estimate_lines: 220
easy: false
---

# Go that nothing runs yet: the notes after a story merges or goes in review, in internal/conductornote

Needs graph-switch's open_deps and list-readers-switch's story_deps. Note is conductor-note-port's, taken as a func in its Deps, so this waits on no story of this epic. New internal/conductornote/story.go, rule for rule from bin/lib/merge.sh:1719-1770 and bin/lib/board.sh:1862-1871: StoryNote (the why when still in review, the blocked stories it readies, held children named apart, the fix-main second note to note_group's conductor); ReviewNote (its text and its skip when SWARM_AGENT is the conductor). It takes note_group, one_off_started and agent_kind as funcs; port-next put them on main. Its unexported package-level names start with its file's stem, so stories sharing the package cannot collide.

Re-read (2026-12-19, reread-port-reconcile, main 19ba193f): story_note changed. A blocked story is ready only when its epic's depends_on is closed too, and one whose epic's depends_on cannot be read is left out. When the blocked stories' depends_on cannot be read at all, the note says the stories it made ready are not listed, in place of listing them or saying there are none, and has no finish: line. internal/graph's StoryDeps and OpenDeps are on main.

**Done when:**
- (1) Go tests with fakes cover: story_note with ready stories, none, held children, a why, still in review, and a fix-main story's second note; review_note's text and its skip. (2) Each goes red on a worktree copy without .git with its rule broken; the PR quotes the FAIL lines. (3) Go testdata holds outputs recorded by running the bash on main over the same cases (the PR names the command that recorded them), and the Go tests match them, so no fixture story of this epic is needed first. gofmt -l . prints nothing; go vet ./... and go test ./... pass, the layer checks included.
- Go tests cover a story held by its epic's depends_on, an epic whose depends_on cannot be read, and a failed read of the blocked stories' depends_on, with its line and no finish: line. Each goes red on a worktree copy without .git with its rule broken; the PR quotes the FAIL lines.
