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

Needs resume-starts-go's internal/resumestart: its Restart, the two starts and the report in restart's form (internal/resumestart/resumestart.go:49-66), which bash's restart_resume runs as `_resume-start restart`. Trust, the version checks, the pane, clean_env, the delivery, Late, Brief, the start, policy, the /goal and the base come in as funcs. internal/restart gains start.go. Resume (restart_resume, bin/lib/lifecycle.sh:545-567): trust for the worktree; claude's and herdr's version checks; the last pane record removed; a pane in the tab; the environment cleaned with the agent's and the story's names and SWARM_RESUME set; resumestart's Restart; the carry-on prompt word for word, delivered with its stderr kept; then Settle. Every die as today. Fresh (restart_fresh, :602-627): FreshReady first (restart_fresh_ready, :637-644: the role's policy known; the /goal preflight; for a Claude builder, trust for the worktree and herdr's version; the base); the brief (restart, or restart-manual), from and to the model; the start with its stderr kept; then Settle, the line `ok (fresh on <model>: <how>)`, the stdout line, and the /goal. Settle (restart_settle, :590-596): only after deliver_prompt's turn-start warning, the late read with who restart, and its die keeping the pane. Every start keeps its stderr in memory, so no temp file is left (restart_run, :575-584); a stop during one is returned as the failure. start.go names SWARM_RESUME, so docs/port/swarm-names.tsv's SWARM_RESUME row adds it.

Re-read (2026-12-22, reread-port-step-up, main 8c4f22409): restart_fresh's refusals are restart_fresh_ready since #1425 (bin/lib/lifecycle.sh:637-644), which restart_build's check mode runs too. It refuses, before anything starts, a role nothing starts now, a /goal Claude Code cannot run, an untrusted worktree or a herdr too old for a Claude builder, and a base that cannot be read. FreshReady is its own func, so restart-go's check mode calls the same one. restart_resume's two starts and the report are Go (`_resume-start restart`).

**Done when:**
- (1) go test ./internal/restart/ passes through fakes with the bash's recorded outputs: a resume that reopens; one refused twice (the pane closed); a refused report; a prompt not delivered; a late read taken and one unsure; a fresh start that runs, one that fails, one not taken up, a manual one's how, a goal that fails; a stop mid-start. (2) On a worktree copy without .git each goes red: SWARM_RESUME not set for the clean, the fresh line logged before Settle, Settle run without the warning. The PR quotes the FAIL lines. (3) tests/port_swarm_names_test.sh passes; gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass.
- Go tests cover FreshReady from the bash's recorded outputs: a role nothing starts, a /goal that cannot run, an untrusted worktree and a herdr too old for a Claude builder (neither checked for a codex one), and a base that cannot be read, each refused with nothing started; Resume calls resumestart's Restart once with the session's argv file. Each goes red on a worktree copy without .git with its rule broken; the PR quotes the FAIL lines.
