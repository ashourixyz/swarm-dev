---
kind: code
status: blocked
epic: port-tell
fix: true
depends_on: [tell-switch, red-scan-switch, agent-field-go, readers-exit, port-agent-starts]
needs: tell-switch: the Go tell and internal/notes' header. red-scan-switch: ReviewPane in cmd/swarm/red_scan.go. agent-field-go: internal/handover's exported pane-record reader.; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [internal/paneagent/paneagent.go, internal/paneagent/paneagent_test.go, cmd/swarm/red_scan.go:ReviewPane, internal/notes/notes.go:header, cmd/swarm/tell.go:note sender, tests/tell_note_test.sh:sender cases, tests/diff_fixtures_tell.sh:sender fixture, scripts/allow/stage-3/note-sender-header.md, docs/reference-review-before-closing.md:note header, scripts/test-map.tsv:internal/paneagent row]
estimate_lines: 220
easy: false
---

# Head a note with its real sender: the lead, a conductor or a review agent

Needs tell-switch: the Go tell, with internal/notes' header live. From other epics: red-scan-switch's ReviewPane (cmd/swarm/red_scan.go), and the pane-record reader, internal/agentnames' RecordName (internal/agentnames/agentnames.go:132). From the v0.31.0 retro: every note is headed `From the lead (<UTC time>):` (agents.sh:1734-1739, internal/notes by then), whoever sends it, which misleads the agent reading it. The sender is read once from HERDR_PANE_ID. New rules package internal/paneagent: one rule over a role, so the exact-record check keeps one copy. The pane's tab record, read with the exported reader (no second parser), names one agent with no retired (-done) suffix; that name's newest agents.tsv line has the role (`conductor` for conduct-<epic>, `review` for review-<slug>); and herdr's agent in that pane holds the name. red-scan-switch's ReviewPane becomes its review call. A conductor's pane heads the note `From conduct-<epic> (<time>):`, and review-<slug>'s pane `From review-<slug> (<time>):`. Any other pane is the lead: `From the lead (<time>):`. So are a stale or retired record, another project's pane, a builder whose story slug makes its name conduct-x or review-x, no HERDR_PANE_ID, and herdr unable to list. So the notes the lead's merge, reconcile and handover send keep `From the lead` (tests/merge_note_test.sh:46, merge_board_note_test.sh:47, handover_note_test.sh:31, next_agents_test.sh:454). The wake prompt's `the lead left you a note` (agents.sh:1580) is unchanged unless the user widens this story. The header changes on purpose, so scripts/allow/stage-3/note-sender-header.md names the exact lines (P14). The note section of docs/reference-review-before-closing.md (:377-398) says who heads a note.

From the plan PR's codex pass: a conductor started by start_conductor is recorded with role `conduct` (bin/lib/build.sh:2891), not `conductor`. Match `conduct`, and test against a real agents.tsv line.

**Done when:**
- (1) Go tests: a note from a conductor's pane is headed with its name, and one from review-<slug>'s pane with that name; each other case (a stale record, a retired name, another project's pane, a builder named conduct-x and one named review-x, no HERDR_PANE_ID, herdr unable to list) is headed `From the lead`. (2) On a worktree copy without .git, they go red with the role check, the retired check and the herdr check each removed, and with the change removed a conductor's note says `From the lead`; the PR quotes the FAIL lines. (3) tests/merge_note_test.sh, merge_board_note_test.sh, handover_note_test.sh and next_agents_test.sh still find `From the lead` on the lead's notes, and red-scan-switch's ReviewPane tests pass unchanged. (4) tests/diff_run.sh --base <base> HEAD differs on tests/diff_fixtures_tell.sh only by the allow entry's lines; gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass; scripts/select-tests.sh --run passes.
