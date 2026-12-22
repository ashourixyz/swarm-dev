---
kind: code
status: blocked
epic: port-step-up
port: true
depends_on: [policy-port, readers-exit, port-story, port-close]
needs: policy-port: internal/policy, which StepRole and the role check read; the epics this one waits on (readers-exit, port-story, port-close): this epic is planned ahead of them, so every story waits until they land
touches: [internal/stepup/stepup.go, internal/stepup/stepup_test.go]
estimate_lines: 260
easy: false
---

# Go that nothing runs yet: step_up's checks, its order and its stop

Needs policy-port's internal/policy for step_role's reads. The rules this epic owns elsewhere come in as funcs, so it builds at once: Story (step-up-story-go), Rank and Next (ladder-go), BuilderModel (builder-model-go), Marker and Failed (step-up-failed-go), the shut, the stalled reads and the rung start (rung-start-go). internal/stepup gains stepup.go. Triggers (STEP_UP_TRIGGERS, bin/lib/lifecycle.sh:93) and the trigger check; StepRole (step_role, bin/swarm.sh:520-534). StepUp (step_up, lifecycle.sh:115-168): every refusal before the close in its order, with nothing closed; the newest agents.tsv line a build on a BUILDER_ROLES role; the role's policy known; the env: names; the trust and /goal preflights; the git dir check; the findings file copied first; the stalled reads, taken from the value the wiring passes only on the auto path and only in its `bg=[01] test=[01] sign=[01]` form, else read fresh through a StallReads func; the marker, the shut (a kept or refused pane refuses, marker and findings gone), the marker again with closed, then the rung. A stop, the context ending with a signal's name as its cause as stopContext gives it (cmd/swarm/signals.go:80), goes to Failed as the bash's EXIT trap does (lifecycle.sh:149). One during the close follows step_up_failed's refusal rule. internal/stepup names no SWARM_ variable: the wiring reads them (tests/port_swarm_names_test.sh scans comments too). Every message word for word, from the bash's recorded outputs.

Re-read (2026-12-22, reread-port-step-up, main 8c4f22409): step_role fails, printing nothing, when a policy read fails, and step_up then dies `step-up: swarm.sh policy could not be read (see above); nothing was closed` before anything is closed (bin/swarm.sh:520-534, bin/lib/lifecycle.sh:129; policy is Go since #1803). StepRole returns that failure, and StepUp refuses with that text.

**Done when:**
- (1) go test ./internal/stepup/ passes through fakes, each case's stdout, stderr, marker file and result recorded from the bash: each refusal before the close; a findings step-up with its file; a stalled one with good reads on the auto path, with malformed ones (read fresh) and by hand (read fresh); the pane kept; the close refused; a stop during the close and one during the rung start; StepRole for code, code-sonnet, code-risky and escalate. (2) On a worktree copy without .git each goes red: the passed reads taken by hand, the marker without closed after the shut, a refusal inside the close leaving its marker, a stop after the close not reaching Failed. The PR quotes the FAIL lines. (3) gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass.
- A Go test covers StepRole failing on a policy read, and StepUp then refusing with step_up's text and nothing closed; it goes red on a worktree copy without .git with the failure read as a role. The PR quotes the FAIL line.
