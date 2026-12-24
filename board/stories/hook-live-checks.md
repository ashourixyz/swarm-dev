---
kind: lead
status: blocked
epic: port-hooks
risk: high
port: true
depends_on: [hook-reminder-switch, hook-state-switch, ghshim-switch, hook-stop-switch, readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers]
needs: hook-reminder-switch, hook-state-switch, ghshim-switch and hook-stop-switch: each merged, and its patch the one the live check runs.; the epics this one waits on (readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers): this epic is planned ahead of them, so every story waits until they land
touches: []
estimate_lines: 0
easy: false
---

# Lead: ship each hook and shim switch to the prerelease ref and check it in a live session

Needs hook-reminder-switch, hook-state-switch, ghshim-switch and hook-stop-switch merged, each in turn. No builder runs it; it is the epic's Your part after each switch, and its patches go through shared-patches' L2 steps, which this does not repeat.
1. Lead: after each switch merges and main's CI on it is green, cut its patch as shared-patches says (L2), and check that stable and prerelease point at their expected tags before and after.
2. Lead: restart the lead's session and one agent's, then check the switch live before the user merges the next hook PR: the reminder line in the lead's session and none in an agent's (hook-reminder-switch); an agent's /clear moving its resume command to the new session, whose next report herdr shows, and a quit releasing its pane (hook-state-switch); a `gh pr view` that logs its line to .swarm/gh-calls.tsv and an INT that ends it with 130 (ghshim-switch); a turn that ends with next naming a step not started is refused, and allowed once it starts (hook-stop-switch).
3. Lead: if a live check fails or the swarm stalls, revert or fix the switch on main, move prerelease back and restart the sessions (L2; HLD:433-436), and log it with `swarm.sh intervene`.
The lead quotes each check and the refs in the PR that finishes this story.

Re-read (2026-12-24, reread-port-hooks, main dba9f730f): the stop rule (#1601) and agent-state's working, idle and blocked reports (#1586) already run in the binary, and shipped before this story. So hook-stop-switch's check is of the session folder and lead lookup it moves, and hook-state-switch's of the /clear move and release, the paths it moves. A prompt and a stop report through the binary today.

**Done when:**
- (1) For each of the four switches, the live check's output is quoted, in merge order, each before the next hooks PR's merge. (2) git ls-remote shows stable and prerelease on their expected tags after each patch, quoted. (3) Either no failure, or each rollback's ref move and restart are recorded.
