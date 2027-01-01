---
kind: code
status: blocked
epic: waits-list
depends_on: [wait-items, wait-ages, waits-missing-rows]
needs: wait-items (WaitItems), wait-ages (WaitAges), waits-missing-rows (the login and board PR rows)
touches: [cmd/swarm/waits.go, cmd/swarm/waits_decisions.go, cmd/swarm/waits_test.go, cmd/swarm/status.go:waiting, internal/status/report.go:waiting, "cmd/swarm/moved_close_test.go:the Waiting on you rows", cmd/swarm/moved_merge_gates_test.go:mergeRows, cmd/swarm/status_waits_test.go, bin/readonly/waits, "cmd/swarm/usage.txt:swarm.sh waits", "AGENTS.md:Commands, Watching", "docs/running.md:Watching a run", "docs/reference-building.md:swarm.sh status", "docs/reference-building.md:swarm.sh waits"]
estimate_lines: 300
easy: false
---

# swarm.sh waits prints everything that waits on the user, each with its age and link

Needs from wait-items: WaitItems, with HoldsUp and Decision. From wait-ages: WaitAges and its words. From waits-missing-rows: the login and board PR rows.

- `swarm.sh waits` prints the Waiting on you section alone. One function in cmd/swarm/waits.go builds the rows, and status calls it too, so the two cannot differ by accident.
- A row is the item's Row, then `, waiting <age>` and its link: the PR URL it already has, the branch's search link, or the board file's path. A question or a login has no URL, so the pane it names stands for the link. The start of each row stays as it is now, since briefs and docs quote it. Question rows keep their text and come first. Blocked stories stay one counted line.
- Every PR row ends `(ready: not checked)` here. waits-ready checks it in `swarm.sh waits`. status keeps these words and adds one line that names `swarm.sh waits`: it ran 2,504 times in 18 days on this board, 45 times in the busiest hour, so it makes no new gh read.
- If the PR runs past 300 lines, open `--decisions` as a second PR: it is its own file. `--decisions` prints the decisions and questions alone, oldest first, each with `holds up: <slugs>` or `holds up nothing on the board`. It is for reading: no prompt or brief tells the lead to ask from it.
- Each flag is its own file that registers its form from an init, as commands do, so waits-projects and waits-since add a file and no shared line. An unknown flag exits 2 with the usage.
- Reuse statusWire for the deadline, the one agent list, the signal catch and the cleanup. Read no pane and work out no next step. Name a cut read in the skipped line.
- Outside herdr, print `questions and logins: not checked; run this inside a herdr pane`, never `nothing`.
- Read-only: a bin/readonly/waits file, no events.tsv line, no file made.
- Update the rows that moved_close_test.go:698 and :714 and the merge-gate fixture's mergeRows expect. Leave mergeRows' check that status calls no gh.
- Docs: usage.txt, AGENTS.md's Watching list, docs/running.md § Watching a run, docs/reference-building.md.

**Done when:**

- A test over a board with a PR, a lead story, a draft epic, a question and a login: status's section and `swarm.sh waits` print the same rows but for status's closing line, each with an age and a link or a pane. Drop the age or the link from one kind and it goes red.
- A test: a story set done between two runs is gone from the second. Keep any memo of the rows and it goes red.
- Through a real `swarm.sh merge` run, a PR held for a protected path, and one held for a required approval, are each on the list in the next run with their tag. Drop the hold read and both go red.
- A test: `--decisions` lists a lead story with the two stories it holds up and a draft epic that holds up nothing, in age order, and no PR.
- A test outside herdr prints the not-checked line, and one with nothing waiting inside herdr prints `nothing`.
- A test: a run leaves events.tsv and the project's file list as they were, calls no gh, and refuses a SWARM_FORBID_PROJECT project before any write.
