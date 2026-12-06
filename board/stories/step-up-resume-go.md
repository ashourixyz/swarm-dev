---
kind: code
status: blocked
epic: port-step-up
port: true
depends_on: [readers-exit, port-story, port-close]
needs: the epics this one waits on (readers-exit, port-story, port-close): this epic is planned ahead of them, so every story waits until they land
touches: [internal/stepup/resume.go, internal/stepup/resume_test.go, internal/stepup/note.go, internal/stepup/note_test.go]
estimate_lines: 280
easy: false
---

# Go that nothing runs yet: step-up --resume and the failed step-up's note

Needs nothing from this epic or another at build time: the lock, Story, Marker, Failed and the rung start come in as funcs. internal/stepup gains resume.go and note.go. Resume (step_up_resume, bin/lib/lifecycle.sh:929-960): a bad slug or no marker refused; the lock tried once, refused with nothing started; the marker's first line read under the lock, an empty or gone one refused with the lock freed and nothing logged; the marker rewritten closed with this run's pid; from there any refusal is a failed resume (Failed with resuming set: no note); Story, the trust and /goal preflights, the rung; the lock freed on every exit, a stop's included. Note (step_up_note, :1118-1159): the story's conductor (its epic's, else the backlog's); nothing once its report is written; herdr's agent list through a ListAgents func bounded at STEP_UP_NOTE_WAIT (120 s), looking for the name on one of this project's panes; the note's text word for word; the tell through a func given the time left; and each warning (the list unread, mktemp, over the wait, a non-zero exit).

**Done when:**
- (1) go test ./internal/stepup/ passes through fakes with the bash's recorded outputs: no marker, the lock held, the marker emptied under the lock, a resume whose start fails (logged, not noted), a resume stopped mid-start (logged, not noted, lock freed), one that starts; a note to a listed conductor, none listed, a report written, the list cut, the tell cut at the time left, a tell that fails. (2) On a worktree copy without .git each goes red: the lock kept after a refusal, the lock kept after a stop, a resume noting its conductor, the tell given the full wait rather than the time left. The PR quotes the FAIL lines. (3) gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass.
