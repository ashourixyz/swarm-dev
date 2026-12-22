---
kind: code
status: blocked
epic: port-step-up
port: true
depends_on: [step-up-resume-go, lead-session-go, handover-slugs-go, close-fields-go, close-arms, bridge-deadline, bridge-starts, readers-exit, port-story, port-close]
needs: step-up-resume-go: Note; lead-session-go: the bounded agent list; handover-slugs-go: OwnPanes; close-fields-go: the conductor name rule; close-arms: nothing now, as no `_conductor-report` arm landed; bridge-deadline, bridge-starts: the bounded and child forms; the epics this one waits on (readers-exit, port-story, port-close): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/step_up_note.go, cmd/swarm/step_up_note_test.go, scripts/test-map.tsv:cmd/swarm/step_up_note row]
estimate_lines: 140
easy: false
---

# The binary's note to a failed step-up's conductor, not yet registered

Needs step-up-resume-go's Note. From other epics: lead-session-go's bounded agent list; handover-slugs-go's OwnPanes; the conductor's name and its report path, read in process: internal/conductor's Name (internal/conductor/conductor.go:37) and internal/boardstate's ConductorReport (internal/boardstate/epic.go:247); bridge-deadline's bounded form and bridge-starts' child form. cmd/swarm/step_up_note.go: newStepUpNote, filling Note's funcs: the conductor and its report read; herdr's agent list through the bounded list at STEP_UP_NOTE_WAIT; and the tell as `swarm.sh tell <conductor> note <file>` under the bounded form at the time left, its stdout sent to stderr so main logs tell:note as today. Registers nothing: step-up-switch passes it to the step-up's run functions.

Re-read (2026-12-22, reread-port-step-up, main 8c4f22409): close-arms added no `_conductor-report` arm; conductor_name runs the binary's `_conductor` (bin/lib/build.sh:722), and the report path is Go in internal/boardstate. The note reads both in process. Its depends_on stays as written.

**Done when:**
- (1) cmd/swarm tests with a herdr stub and a stub swarm.sh: a note to a listed conductor (the tell's argv and file), none listed, a report written, the list cut at the wait, and the tell given the time left. (2) On a worktree copy without .git each goes red: the tell given the full wait, the tell's stdout left on stdout. The PR quotes the FAIL lines. (3) go test ./... (internal/layers included) passes; gofmt -l . prints nothing; scripts/test-map.tsv maps cmd/swarm/step_up_note.go.
