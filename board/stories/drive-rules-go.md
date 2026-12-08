---
kind: code
status: blocked
epic: v041-fixes-speed
fix: true
depends_on: []
needs: the epics this one waits on (): this epic is planned ahead of them, so every story waits until they land
touches: [internal/drive/drive.go, internal/drive/plan.go, internal/drive/drive_test.go, scripts/test-map.tsv:internal/drive row]
estimate_lines: 280
easy: false
---

# Go that nothing runs yet: the drive's timer, its lock rule, its tick plan and which need lines are new, in internal/drive

https://github.com/ashourixyz/swarm-dev/issues/1530 (Refs). New rules package internal/drive, with no caller: drive-entry-go wires it. Due(last tick, now) is true once TICK_MINUTES (a named constant, 10) have passed. Take(pid file content, holder alive) says take, held or take over: no file takes; a live holder holds; a dead one is taken over. Plan(inputs) gives the tick's actions and needs, from inputs the caller reads: uncollected reports, stalls' emptied-epic `exit: swarm.sh finish <epic>` and idle-conductor lines, the held review passes with their recorded and current heads and whether the hold cleared, the last tidy, collect and release times, tidy_minutes, whether load is over max_load, the conductors woken on the last tick and the board's kind: lead stories. Actions are a closed list of five swarm.sh forms: `close <conductor>` after keeping its report (collect), `tell <conductor> note <file>` (wake), `finish <epic>`, `review <slug> --head <sha> <url>` when the recorded head is the current one, and `tidy --yes`. TidyDue is true when tidy_minutes passed since the last tidy, or a collect or release is newer than it. While load is over max_load, Plan holds the wake, the one action that starts new work, and says so in a need. A kind: lead story or epic is never acted on. Needs are one line each: a collected conductor's report, named by its kept file (the report says what waits on the user); a ready kind: lead story, which names an owner's decision; a conductor woken on the last tick and still idle; a held review pass whose head moved. NewNeeds(needs, seen) gives the need lines not in the seen set and the new seen set, so a standing need is printed once until it changes. No action kind merges, releases or edits code, and a test enumerates the kinds.

**Done when:**
- (1) go test ./internal/drive/ passes with cases for each action and each need; Due before and after TICK_MINUTES; Take on no file, a live holder and a dead one; TidyDue on the timer, after a collect and after a release; the load hold dropping the wake only; a kind: lead story left alone; NewNeeds printing a need once and again after it changes; and a test that the action kinds are exactly the five named. (2) go test -v ./internal/layers/ passes: internal/drive starts no process, touches no file and reads the time only through internal/clock. Each case fails when its part is removed, proved on a worktree copy without .git (AGENTS.md).
