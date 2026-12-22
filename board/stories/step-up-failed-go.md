---
kind: code
status: blocked
epic: port-step-up
port: true
depends_on: [readers-exit, port-story, port-close]
needs: the epics this one waits on (readers-exit, port-story, port-close): this epic is planned ahead of them, so every story waits until they land
touches: [internal/stepup/marker.go, internal/stepup/marker_test.go, internal/stepup/failed.go, internal/stepup/failed_test.go]
estimate_lines: 170
easy: false
---

# Go that nothing runs yet: the step-up marker and the failed step-up

Needs nothing at build time: the note (step-up-resume-go's Note) and the event write come in as funcs. internal/stepup gains marker.go and failed.go. Marker (step_up_marker, bin/lib/lifecycle.sh:227-235): the first line, `pid <n>`, then `closed`, written to <file>.tmp and renamed, the format internal/noagent's StepUpRunning and StepUpClosed read (internal/noagent/procs.go:172-263); the pid is a value its caller passes. Failed (step_up_failed and step_up_die, :243-257,367-384): nothing on success. One that stopped inside the close with the pane still open is a refusal: marker and findings go, and nothing is logged or noted. Else the step-up:failed line once (unless step_up_die logged it), with the die's message or `exit <n>` as its why; the note unless a resume; then on the auto path its text and STEP_UP_PARTWAY, else the status kept. A stop is a status of 128 + the signal's number, as the bash's traps exit (:283). Every message word for word, from the bash's recorded outputs.

**Done when:**
- (1) go test ./internal/stepup/ passes with cases recorded from the bash: the marker's three forms and its rename; a failure by hand (status kept), on the auto path (text and 4), on a resume (no note), after a die (logged once, its message the why), inside the close with the pane kept (no line, marker gone), and a TERM stop (`ok (exit 143)`, 143 by hand, 4 on the auto path). (2) On a worktree copy without .git each goes red: the failed line logged twice after a die, a resume noting its conductor, the marker written in place without the rename. The PR quotes the FAIL lines. (3) gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass.
