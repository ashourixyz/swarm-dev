---
kind: code
status: blocked
epic: port-wait-agent
port: true
depends_on: [readers-exit]
needs: the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [tests/agent_liveness_test.sh:pc checks, tests/agent_liveness_test.sh:race check]
estimate_lines: 190
easy: false
---

# agent_liveness_test.sh's pane_check checks drive swarm.sh wait from outside

Needs nothing. Tests only, on the bash (P2 step 1). tests/agent_liveness_test.sh's pc() (:107-108) and the race (:152-156) source agents.sh and call pane_check with pane_text and turn_ended stubbed. Rewrite the checks at :111-156 to drive `swarm.sh wait <agent> <ms>` with goal on and a herdr stub whose `agent read` prints the case's pane file and whose list gives the agent's status. With goal on a builder is never resumed, so each run logs the stop it sees and ends `stuck: api error`. The cases: a resume not taken up, a tell to a long slug, a stop near the window's top that scrolls, a resume and a second error before the next read, a prompt scrolled out, two stops with no prompt and a reply between, a tool result reading API Error:, a quoted denial. The race becomes eight `swarm.sh wait` runs at once on one stop, which log one incident. Use `swarm.sh wait`, never `status`: status is port-status's Go by the time this builds. The status() checks at :58-104 already drive swarm.sh: leave them. Keep each check's name and count.

**Done when:**
- (1) tests/agent_liveness_test.sh passes on the bash, and none of the rewritten checks sources bin/lib. (2) The PR's table has one row per rewritten check: its name and count, the rule it guards, the mutation and that check's own FAIL line on a worktree copy without .git. The mutations include the stop id's turn compare dropped, the no-prompt line compare dropped, the lock never taken (the race logs more than one), the resumed-sum compare dropped, and two false-positive ones for the negative screens: pane_stop taking an indented ⎿ API Error: as a stop (the tool-result check) and taking a denial quoted in an agent's text (the quoted-denial check). (3) scripts/select-tests.sh --run passes.
