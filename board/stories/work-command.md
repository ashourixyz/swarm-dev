---
kind: code
status: blocked
epic: work-list
depends_on: [work-owner, work-pr-facts, work-last-movement]
needs: "work-owner: the owner rule in internal/work/owner.go. work-pr-facts: the read of open PRs in internal/work/prs.go. work-last-movement: the last-movement rule and git reads in internal/work/moved.go."
touches: ["cmd/swarm/work.go", "cmd/swarm/work_test.go", "internal/work/list.go", "internal/work/list_test.go", "bin/readonly/work", "cmd/swarm/usage.txt:work", "docs/running.md:where everything stands", "docs/running.md:Watching a run, the swarm.sh work row", "docs/reference-lead.md:swarm.sh work", "AGENTS.md:Commands, the swarm.sh work line", "cmd/swarm/stall_reads.go:stallReadsDeps", "cmd/swarm/stalls.go:board"]
estimate_lines: 340
---

# Add swarm.sh work, which lists every open story and epic with its owner and last movement

Needs from work-owner: the owner rule in internal/work/owner.go.
Needs from work-pr-facts: the PR read in internal/work/prs.go.
Needs from work-last-movement: the last-movement rule and its git reads in internal/work/moved.go.
Add `swarm.sh work`: cmd/swarm/work.go does the reads and internal/work/list.go orders and words the rows.
One row for each story and epic on the board that is not done, `later`, `draft` and `split` ones included: its slug, whether it is a story or an epic, its owner, its last movement as a UTC time with the event's name and how long ago, and what it waits on.
Longest quiet first, and a row whose last movement is not known comes before them all.
Reuse what is there: stallsRead.board for the board, statusWire's 30-second deadline, agent list and waitsItems for the user's items (not waitsRows, which edits .swarm/logins), stallReadsDeps and sessionNewest for the builder reads, and stallsRead.spent before each repo's GitHub read.
Stalled.Reads can write an incident line: call it with SignHeld set to do nothing, and change nothing in what `stalls` does.
Those helpers drop the errors of the session, pane and worktree reads.
Give `work` a form that keeps them, so a failed read is said on the row.
stallsRead.board reads findings only for ready stories and lists the epics' README.md.
`work` needs the findings of a story in review too, and skips the README.
Rows are keyed by kind and slug.
A read that failed or was cut is said on each row it touches and, for a cut, in the last `skipped (over 30 s)` line.
Outside herdr, an owner that needs the agent list says it was not checked. bin/readonly/work keeps the command out of events.tsv, and it is not `timed`.
Any argument exits 2 with the usage; later epics add their own forms.
Docs in the same PR: docs/running.md gets a table row and a short part on where everything stands and what `work` adds to `status` and `waits`; docs/reference-lead.md gets the command with the counted events by name, one a line, what does not count, and the owner table; AGENTS.md gets one line under Commands, Watching.
Run the humanizer skill over the docs.

**Done when:**

1. TestWorkCommand runs the command as its own process over a fixture board with stub git, gh, herdr and claude, and checks whole rows and their order. It goes red if a story, an epic, or a later, draft or split item is left out, or if the order is reversed.
2. The fixture walks one story through ready, building, PR open with no review agent, under review, in the merge queue and waiting on the user by changing only files and stub answers, and the printed owner is right at each. It goes red if a fact is wired to the wrong place.
3. With gh failing, GitHub's budgets spent, herdr unreadable, git failing, or a read cut at the deadline, each affected row says what was not read and why. No case prints `0`, a blank or a missing row.
4. Running it leaves every file under the project as it was, except what its gh reads keep, and events.tsv gets no line.
5. A story whose events and agents.tsv lines name an older version, or none, has a full row.
6. The existing tests of `status` and `waits` pass unchanged.
7. TestDocsText passes, and a test fails if docs/reference-lead.md leaves out the name of a counted event or an owner in internal/work.
8. The PR quotes how long one run on this board took, with no row from it.
9. With each of the session, pane and worktree reads failing in turn while the others answer, the row says which was not read. `stalls` prints what it did before.
