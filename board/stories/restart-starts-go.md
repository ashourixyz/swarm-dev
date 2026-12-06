---
kind: code
status: blocked
epic: port-step-up
port: true
depends_on: [resume-starts-go, readers-exit, port-story, port-close]
needs: resume-starts-go: internal/resumestart's Reopen and Report; the epics this one waits on (readers-exit, port-story, port-close): this epic is planned ahead of them, so every story waits until they land
touches: [internal/restart/start.go, internal/restart/start_test.go, docs/port/swarm-names.tsv:SWARM_RESUME row]
estimate_lines: 280
easy: false
---

# Go that nothing runs yet: restart's resumed and fresh starts

Needs resume-starts-go's internal/resumestart (Reopen and Report in restart's form). Trust, the version checks, the pane, clean_env, the delivery, Late, Brief, the start, policy, the /goal and the base come in as funcs. internal/restart gains start.go. Resume (restart_resume, bin/lib/lifecycle.sh:1275-1314): trust for the worktree; claude's and herdr's version checks; the last pane record removed; a pane in the tab; the environment cleaned with the agent's and the story's names and SWARM_RESUME set; Reopen and Report; the carry-on prompt word for word, delivered with its stderr kept; then Settle. Every die as today. Fresh (restart_fresh, :1348-1376): the role's policy known; the /goal preflight; the base; the brief (restart, or restart-manual), from and to the model; the start with its stderr kept; then Settle, the line `ok (fresh on <model>: <how>)`, the stdout line, and the /goal. Settle (restart_settle, :1336): only after deliver_prompt's turn-start warning, the late read with who restart, and its die keeping the pane. Every start keeps its stderr in memory, so no temp file is left (restart_run, :1321); a stop during one is returned as the failure. start.go names SWARM_RESUME, so docs/port/swarm-names.tsv's SWARM_RESUME row adds it.

**Done when:**
- (1) go test ./internal/restart/ passes through fakes with the bash's recorded outputs: a resume that reopens; one refused twice (the pane closed); a refused report; a prompt not delivered; a late read taken and one unsure; a fresh start that runs, one that fails, one not taken up, a manual one's how, a goal that fails; a stop mid-start. (2) On a worktree copy without .git each goes red: SWARM_RESUME not set for the clean, the fresh line logged before Settle, Settle run without the warning. The PR quotes the FAIL lines. (3) tests/port_swarm_names_test.sh passes; gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass.
