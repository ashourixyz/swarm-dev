---
story: tidy-stop-lead
kind: stage
---

# usage names tidy --stop-old-lead

`swarm.sh tidy --stop-old-lead` sends TERM to the processes plain `swarm.sh tidy` lists as targets under a superseded lead, so swarm.sh's usage gains a line for it after `swarm.sh tidy --board`'s.
The fixture is `usage`.

## usage stdout

```diff
 #   swarm.sh tidy --board                                   list, changing nothing and with no gh call, the stories and epics to go through with the user, one line each with its reasons and the day git last changed it: a later or blocked story unchanged for TIDY_BOARD_DAYS (30), a story whose epic: is off the board, a story whose depends_on is neither on the board nor in its git history, and an active epic whose stories have all left the board
+#   swarm.sh tidy --stop-old-lead                           typed by the user or the lead, never run by the lead's drive, and with nothing before or after it: send TERM, and no other signal, to each target plain tidy lists under a superseded lead's Claude process, children first, each once a new ps read right before it shows the same process (pid, start and every process over it), still a target; print each one's pid, kind and what became of it (sent TERM, sent TERM, still running, or left: and why); a running merge, a shared process and the current lead's processes get nothing; an agent's session, a lead file or a first ps read that fails exits 1 with nothing stopped, and any other run exits 0
```
