---
kind: code
status: blocked
epic: helpers-reports
port: true
depends_on: [helpers-shared-base, helpers-shared-sections]
needs: Nothing unmerged: eventsoutcome.Outcome and report's StepUp, EscalateBuild and AgentName are on main.; helpers-shared-base (the store file methods) and helpers-shared-sections (the runner that sends a ported section through the binary): this epic is planned ahead of them, so every story waits until both land
touches: [internal/outcomesrows/outcomesrows.go, internal/outcomesrows/steps_test.go, internal/outcomesrows/testdata/steps]
estimate_lines: 290
easy: false
---

# Go that nothing runs yet: outcomes_rows.py's events pairing (escalation steps, tells, closes, step-ups, attempts)

Go that nothing runs yet (P10; rows-switch switches it). internal/outcomesrows, with its package comment, gains outcomes_rows.py's events pairing, rule for rule:
- the build record, Midnight and Secs (:41-54): strptime's rules, so a one-digit month or day passes;
- Of (:83-89): by slug or agents.tsv name, or by the 32-character cut;
- the ok-line read (:91-111): only ok and `ok (...)` lines count; an escalate counts only when EscalateBuild says it started a build; step-ups through StepUp;
- the escalation cycles and the tell and close counts (:112-147), and each slug's tell:findings times (:148-152);
- the step-up pairing and its close cause (:153-173), and the attempts (:174-177).
It takes builds whose slug, start and time are already set, so it reads no session log. The escalate role's model is an argument. The Go test starts no python3, so it outlives the .py (internal/trust/trust_test.go's pattern): each case's answer sits in internal/outcomesrows/testdata/steps/ (the agents.tsv and events.tsv fixtures, and the step and count columns, close_cause, attempts and the times column outcomes_rows.py printed), recorded once from a run of outcomes_rows.py whole over them, with no session logs (every build starts at midnight) and with logs that set only cwd and timestamp, and the PR shows that python3 run. Fixtures: tests/outcomes_test.sh's escalation and step-up cases, two step-ups of one target, a retry whose brief was never taken, a dialog accepted and one dismissed, a bare tell, a refused tell, a time that does not parse.

**Done when:**
- (1) The Go test passes, byte for byte, over those fixtures. (2) On a worktree copy without .git it goes red when a refused tell is counted, when a step-up's replaced build gets no close, and when a rung counts as an attempt. The PR quotes the FAIL lines. (3) go test ./... and scripts/select-tests.sh --run pass.
