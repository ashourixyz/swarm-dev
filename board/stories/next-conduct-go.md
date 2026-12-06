---
kind: code
status: blocked
epic: port-next
port: true
depends_on: [sessions-go, foundation-exit, port-release-gates]
needs: sessions-go: SessionState and LoginExpired; the epics this one waits on (foundation-exit, port-release-gates): this epic is planned ahead of them, so every story waits until they land
touches: [internal/next/conduct.go, internal/next/conduct_test.go, internal/next/testdata/conduct/]
estimate_lines: 300
easy: false
---

# Go that nothing runs yet: which conductors run, and starting one for ready work

Needs sessions-go: SessionState and LoginExpired. Adds internal/next/conduct.go, rule for rule: RunningConductors (bin/lib/board.sh:835, over the one agent listing next reads, own panes as a func), ConductorStop (:843), ConductReady with --say (bin/lib/merge.sh:1950-2017), ConductStop (:2047), ReportCollected (:2019, events.tsv through eventsoutcome) and GroupConductor (:1924). group_of stays bash: only merge's notes use it. The start is a func the wiring fills by running `swarm.sh conduct <epic|--backlog>` as a command, never a copy of start_conductor. That command logs its own `conduct` event when dispatched (bin/swarm.sh:1578-1586), so ConductReady writes no event: one event per start. Its warning takes the command's last output line, as bash's tail -1 does (merge.sh:2001). Reads before a start fail closed on a cut read. conductor_name, conduct_epic, ConductorReport, agent_field, stop_kind, BoardReady, OneOffStarted, allowrule.Stop (merge-rule-go) and the window's cut count come in as funcs in ConductDeps, so this waits on no story here. Unexported names start with conduct. Go testdata records the bash's outputs.

**Done when:**
- (1) The Go test passes, each want as the bash gave it: herdr's list failing; a running conductor stopped on auth, stuck and model; a reported conductor; another project's agent holding the name; an uncollected report; the merge-rule stop said once for two groups; no board change since the report; a backlog story listed not started; HERDR_ENV unset; a read cut before the start; a start that works and one that fails (its warning); --say's two no-ready lines and `runs already`; a running conductor whose cut name maps to a long epic (tests/agent_names_test.sh:67).
- (2) With a start func that records its calls, a start that works and one that fails each call it once, and ConductReady appends no event of its own.
- (3) On a worktree copy without .git, it goes red when a cut read still starts a conductor, and when a retired <name>-done2 counts as running. The PR quotes the FAIL lines.
- (4) go test ./..., the layer checks (internal/layers) and scripts/select-tests.sh --run pass.
