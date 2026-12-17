---
kind: code
status: blocked
epic: port-tell
port: true
depends_on: [readers-exit, port-agent-starts]
needs: the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [internal/notes/notes.go, internal/notes/notes_test.go, internal/notes/wake.go, internal/notes/wake_test.go, scripts/test-map.tsv:internal/notes row]
estimate_lines: 290
easy: false
---

# Go that nothing runs: a note to a conductor's inbox, and the prompt that wakes it

Needs nothing from this epic or another: tells-files-go's Lock, agent-field-go's Field, deliver-prompt-go's prompt.Deliver in its once form, and tell-arms' `_upgrade-state` and `_conduct-epic` arms come in as funcs in its Deps, filled by tell-wire and note-wake-wire. New rules package internal/notes, from tell_agent's note branch (agents.sh:1727-1747) and the note_wake family (:1544-1628). Before the note: a gone check through UpgradeState. The inbox is .swarm/inbox/<name>.md. The note is `From the lead (<UTC time>):`, a blank line, the file and a blank line, built first and appended once. QueuedSent is merge.sh's queued_sent (:3787-3794), whose only caller is tell: each `queued: ... with no review on <sha7>` line's head goes into .swarm/state/watch-seen once. A review agent's .swarm/reviews/*.stop.md gets its .told marker. It prints `noted <name>`, ending `, and prompted it to read its inbox now` when the wake prompt went (agents.sh:1746). Wake, Now, Due, Left and Later, from note_wake to note_wake_left. Now prompts only when the inbox is there, there is no report (through ConductEpic), no .upgrade under an hour old, a wake is due, and the conductor is idle, or busy with between_turns holding (agents.sh:1572). A state the Deps report as cut reads as busy: no prompt. It stamps .woke under the lock and sends the prompt text once, with `--backlog` for the backlog's conductor. A failed prompt's stamp is taken back, with both warnings. Later makes .later with O_EXCL, holding `<epoch>.<random>`, after removing one older than 2 x NOTE_WAKE_SECS + 60 s, and starts its run through a func. Run, which note-wake-wire's entry calls, sleeps Left, once more if no wake is due, finds the pane that holds the name then, runs Now, and removes .later only while that holds its token. NOTE_WAKE_SECS is SWARM_NOTE_WAKE_SECS, default 60.

**Done when:**
- (1) Go tests through fakes, from tests/tell_note_test.sh's cases: a note mid-turn lands with no prompt; one after the turn wakes once; two notes inside the minute wake once and the later check sends one more; none goes once the inbox was read; a report or a fresh .upgrade sends none; a cut state read sends none and the note still lands; a held lock warns; a failed prompt warns and lets the next note prompt; the later wake reaches the pane that holds the name then; a queued: line's head reaches watch-seen once; a stop note gets its .told. (2) Each goes red on a worktree copy without .git with its rule broken: Due always true, the stamp kept after a failed prompt, the later wake sent to the old pane. The PR quotes the FAIL lines. (3) gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass; scripts/test-map.tsv maps internal/notes.
