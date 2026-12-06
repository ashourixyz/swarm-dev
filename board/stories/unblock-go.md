---
kind: code
status: blocked
epic: port-board-writers
port: true
depends_on: [graph-go, board-lists-go, base-port, stack-on-clash, readers-exit]
needs: graph-go: open_deps in internal/graph. board-lists-go: StoryDeps. base-port: internal/base's RepoDir and the base read story_base makes. stack-on-clash: bin/lib/board.sh's unblock as it leaves it, the stacked rule this ports.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/unblock/unblock.go, internal/unblock/unblock_test.go, internal/unblock/testdata/, docs/port/fields.tsv:story-held_by row, docs/port/fields.tsv:story-prs row, docs/port/fields.tsv:story-repo row, docs/port/fields.tsv:story-status row, docs/port/fields.tsv:epic-parent row, docs/port/fields.tsv:epic-status row, docs/port/fields.tsv:epic-unasked_plan row]
estimate_lines: 300
easy: false
---

# Go that nothing runs yet: unblock's rules, with stacked_on, open_pr and build_exists, in internal/unblock

Needs graph-go's open_deps, board-lists-go's StoryDeps, base-port's internal/base (RepoDir and the base read story_base makes), and unblock as stack-on-clash leaves it. Planned ahead of its dependency epics (2026-12-06): it waits on readers-exit and the epics before it. Reuses internal/events' Appender (on main) and next_step's Go board_ready, last_event and worktree_for, which port-next adds (contradictions: the lead names the slugs before this story is written). New rules package internal/unblock, rule for rule: Unblock (bin/lib/board.sh:2994), Startable (unblock_startable, :3028), StackedOn (bin/lib/merge.sh:4726; unblock is its one caller), OpenPR (open_pr, board.sh:2981), BuildExists (:2960) and StoryBase (:2964). Writes go through a Set func the caller gives, so this story does not wait on the state writer; for each story it calls Set once with every key, logs `unblock <slug>` through the Appender, then prints its line, in bash's order. OpenPR reads origin's URL through iface.Repo and runs gh pr list through iface.CodeHost.Run. The bound comes in as a parameter, writer-bounds' UNBLOCK_WAIT (60 s), so internal/ names no SWARM_ name. The startable line's `(its PR <url> was closed unmerged)` takes prs as bash's sed does. docs/port/fields.tsv's rows for story held_by, prs, repo and status (:24, :30, :31, :33) and epic parent, status and unasked_plan (:39, :43, :44) point read_by at the Go functions in place of board.sh:unblock, unblock_startable, story_base and merge.sh:stacked_on, as port_fields_test.sh asks of a port that moves a reader. Testdata is recorded from the bash over fixture boards with gh and git stubs, and the PR shows that run.

**Done when:**
- (1) go test ./internal/unblock/ passes with each want recorded from the bash: every dep done; an open dep with and without an open PR; a dep in another repo; a dep in review with prs:; a build already there (exit 2's not stacked line); held_by with and without its worktree; a hand-step dep; gh failing; startable for an epic, --backlog, a gone epic and a reopen. A counting Set double sees one call per story with every key. (2) On a worktree copy without .git, FAIL lines with a dep that has no PR stacked on, with held_by kept when the worktree is gone, with two Set calls for one story, and with the reopen mark missing; the PR quotes them. (3) The PR adds no Go copy of board_ready, last_event or worktree_for: it calls the ones port-next added. tests/port_fields_test.sh passes. gofmt -l . prints nothing; go vet ./... and go test ./... pass.
