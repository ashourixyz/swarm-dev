---
kind: code
status: blocked
epic: port-reconcile
port: true
depends_on: [note-path-go, tell-switch, lead-session-go, agent-field-go, nopy-expect, readers-exit, port-tell]
needs: note-path-go: the inbox. tell-switch: the Go tell, and conductor_note as it leaves it. lead-session-go: the bounded agent list. agent-field-go: Field. nopy-expect: FX_EXPECT.; the epics this one waits on (readers-exit, port-tell): this epic is planned ahead of them, so every story waits until they land
touches: [internal/conductornote/note.go, internal/conductornote/note_test.go, internal/conductornote/doc.go, cmd/swarm/conductor_note.go, bin/ported/_conductor-note, bin/lib/merge.sh:conductor_note, tests/diff_fixtures_notes.sh, tests/nopy_list.txt:conductor_note_body line, docs/port/exit-codes.tsv:_conductor-note rows, docs/port/swarm-names.tsv:SWARM_NOTE_HERDR_WAIT row, scripts/test-map.tsv:internal/conductornote row]
estimate_lines: 300
easy: false
---

# conductor_note runs in Go, and bash's conductor_note runs the binary

Needs note-path-go's inbox, tell-switch's Go tell (it last changed conductor_note), lead-session-go's bounded agent list (the Runner's Agents(bound)), agent-field-go's Field and nopy-expect's FX_EXPECT. P2's port PR for conductor_note, in wave 1 so review's Go Note and merge's bash never run two copies (P3). New internal/conductornote/note.go and doc.go, rule for rule from bin/lib/merge.sh:1647-1677: Note (one bounded agent list, bounded as bound_herdr bounds it with SWARM_NOTE_HERDR_WAIT, else HERDR_LIST_WAIT, checked to parse; no conductor or a written report gives the ready now: line; the finish: line under NOTE_FINISH once no agent work is left, on a copy; the tell; every warning as bash words it). It takes agent_work_left, conductor_report and the group names as funcs; port-next put them on main (internal/next's AgentWorkLeft, internal/boardstate's ConductorReport). Entry `_conductor-note <group> <note-file> [slugs]` with NOTE_FINISH and NOTE_WHAT passed through, its marker, reached by binary_run; bash conductor_note becomes one binary_run line, so story_note, ready_tell and review_note do not change. bound_herdr, note_agents and herdr_from stay for handed_review and ready_tell. Body fixture fx_conductor_note_body in tests/diff_fixtures_notes.sh with FX_EXPECT. docs/port/swarm-names.tsv's SWARM_NOTE_HERDR_WAIT row names the Go. Its unexported package-level names start with its file's stem, so stories sharing the package cannot collide.

Re-read (2026-12-19, reread-port-reconcile, main 19ba193f): the note goes through the Go tell now: bash runs `_tell --herdr-wait <SWARM_NOTE_HERDR_WAIT, else HERDR_LIST_WAIT>` in the background and warns on a non-zero exit (bin/lib/merge.sh:1666-1667). Note calls that tell in process with the same bound; the note's header is tell's.

**Done when:**
- (1) bash conductor_note is one binary_run line. (2) Go tests with fakes cover: a note sent; herdr that cannot list; no conductor and a reported one, with and without slugs; the finish: line added and its copy failing; a tell that fails. Each goes red on a worktree copy without .git with its rule broken; the PR quotes the FAIL lines. (3) tests/diff_run.sh --base <the tree before> <head> is clean for fx_merge_direct, fx_merge_board and fx_conductor_note_body. (4) tests/merge_note_test.sh, merge_board_note_test.sh and handover_note_test.sh pass; tests/nopy_test.sh passes with `conductor_note_body python3 awk sed perl`, its FX_EXPECT met. gofmt -l . prints nothing; go vet ./... and go test ./... pass, the layer checks included. shellcheck and make check pass; scripts/select-tests.sh --run passes.
- It keeps to-lead-notes' path (issue 2033, https://github.com/ashourixyz/swarm-dev/pull/2130): a conductor's note in .swarm/inbox/to-lead-<epic>-<topic>.md still prints its `wait --lead` line within one poll; that story's tests pass unchanged.
- A Go test checks that the tell Note runs carries the herdr-wait bound, and that a failed tell gives bash's warning. Each goes red on a worktree copy without .git with its rule broken; the PR quotes the FAIL lines.
