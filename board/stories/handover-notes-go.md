---
kind: code
status: blocked
epic: helpers-reports
port: true
depends_on: [helpers-shared-base, helpers-shared-sections]
needs: Nothing unmerged: merge.Loads and merge.Str, json.loads and %s as python3 gives them, are on main (internal/merge/pyvalues.go, https://github.com/ashourixyz/swarm-dev/pull/1190).; helpers-shared-base (the store file methods) and helpers-shared-sections (the runner that sends a ported section through the binary): this epic is planned ahead of them, so every story waits until both land
touches: [internal/handover/notes.go, internal/handover/notes_test.go, internal/handover/testdata/notes.json]
estimate_lines: 230
easy: false
---

# Go that nothing runs yet: handover.py's snapshot.md and RESTORE.md text

Go that nothing runs yet (P10; handover-switch switches it). internal/handover gains the two notes' text, rule for rule:
- PRLines (:202-214) and AgentLines (:217-228) from HANDOVER_PRS, HANDOVER_AGENTS and their _ERR values, passed in. They decode with merge.Loads and print with merge.Str, the one Go copy of json.loads and %s on main, so no new writer is added (P3). Only the fields each names are printed: number, title, headRefName, isDraft and url; name and pane_id. A value the Python would raise on (a list item that is no object, JSON that is no list) fails, as handover.py's traceback does.
- the snapshot (:231-235) and RESTORE.md (:238-276): the board-repo branch, HANDOVER_BOARD's folder, the empty-patch branch, the memory block, the session-log line and its plural, one line per skipped path. The time, the paths, the patch's size and the skipped list are arguments.
The Go test starts no python3, so it outlives the .py (internal/trust/trust_test.go's pattern): each case's answer sits in internal/handover/testdata/notes.json, recorded once from pr_lines, agent_lines, write_snapshot and write_restore, imported from handover.py with python3 -I, and the PR shows that python3 run. Cases: no PRs, gh's error, JSON that is no list, a draft, a null title, a title that is a list and one that is an object, a number written as a float, herdr's list with panes in and out of this project's, a board in its own repo, an empty and a non-empty patch, 1 and 2 session logs.

**Done when:**
- (1) The Go test passes, byte for byte, over every case. (2) On a worktree copy without .git it goes red when AgentLines prints an agent outside this project's panes, when a null title prints as empty, and when the empty-patch branch is lost. The PR quotes the FAIL lines. (3) go test ./... and scripts/select-tests.sh --run pass.
