---
kind: code
status: blocked
epic: helpers-panes
costs: none
port: true
depends_on: [helpers-shared-base, helpers-shared-report]
needs: Nothing from helpers-shared: tests only.; helpers-shared-base (the store file methods, go-store-files) and helpers-shared-report (report.session_log in Go, go-report-logs): this epic is planned ahead of them, so every story waits until both land
touches: [tests/herdr_events_test.sh:busy stream check, tests/herdr_events_test.sh:dribble check, tests/herdr_events_test.sh:nopy stub]
estimate_lines: 150
easy: false
---

# tests/herdr_events_test.sh checks herdr's event stream through swarm.sh wait alone

Tests only, against the bash; no file under bin/ changes. tests/herdr_events_test.sh already drives `swarm.sh wait <agent>` against a fake socket server, but reaches inside three times. busy.py imports herdr_events.py to test a stream that never runs dry (:141-157). :184 runs herdr_events.py by its path (the dribble case). :188-192 write a python3 stub keyed on herdr_events.py. Rewrite them to drive swarm.sh wait. (a) The never-dry stream: a server mode that answers the subscription, then sends another pane's events without a pause; wait, under a perl alarm, must end at its deadline as a timeout. A held reply cannot stand in for it: here every read succeeds, so only the read loop's deadline check ends the wait (herdr_events.py:131-133). (b) The dribble case through wait, under the alarm. (c) In place of the python3 stub's 127 and 1, a server that accepts and closes at once, so the stream fails (exit 2) and wait polls herdr agent wait. The drop case (:194-197) stays. A missing socket is no case for the helper: herdr_events returns before it runs (agents.sh:1707-1709). The fake server may stay a python3 script the test writes.

**Done when:**
- (1) The test names no bin/lib/*.py file and writes no python3 stub. (2) It passes on the bash. (3) On a worktree copy without.git, a check goes red for each of herdr_events.py's rules broken in turn: the deadline check dropped from the read loop (the busy case runs to the alarm), gone on pane.closed dropped, the agent.get confirm removed (the stale case), and exit 2 on a failure changed to 3, which wait reads as a timeout (the closing-server and drop cases stop polling herdr agent wait). Exit 2 to 1 is no proof: herdr_step treats them alike (agents.sh:1716-1724).
