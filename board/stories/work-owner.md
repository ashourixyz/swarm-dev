---
kind: code
status: ready
epic: work-list
depends_on: []
touches: ["internal/work/owner.go", "internal/work/owner_test.go", "internal/stalls/stalls.go:conductor", "internal/stalls/stalls.go:started", "internal/stalls/stalls.go:clashes"]
estimate_lines: 300
---

# Name one owner for each state a story or epic can be in

Needs no other story.
Add the rules file internal/work/owner.go: given a stalls.Board, a slug and the few facts the board lacks, it returns one owner (user, lead, conductor, builder or review agent) and what the item waits on, as a kind and a name.
It reads nothing and is wired by work-command.
The extra facts are plain fields the wiring fills: the items `waits` gives the user, by kind and slug, since a story and an epic may share a slug; herdr's agents by name and status, or why they could not be read; the PR (open, in the merge queue, checks pending or red, head); the newest `hold` line's why.
Do not import internal/next: quiet-work makes next use this package.
First match wins for a story: (0) the PR is in the merge queue: review agent, waits on the queue, whatever `waits` still lists; (1) an item `waits` lists as the user's (a ready story no agent builds, later, kept, a merge, a refused merge), or an agent of it that herdr shows blocked on a prompt: user; (2) the lead's hold, escalated, a lead story whose every You: step is decided, or blocked by hand: lead; (3) an open dependency and no build started: conductor, waits on that slug (a stacked build runs while its parent is open, and the rows below own it); (3a) a PR that has merged while its story is still on the board: lead, waits on reconcile; (3b) a red check on the PR's head, before or after its review passed: its builder while one is live, else the conductor, waits on the failed check; (4) passed on its head, green, and the swarm's to merge: review agent, waits on the merge; (5) builder working, or live with no PR, or live with findings on this head: builder; (6) a review round under way (the ReviewCandidates rule, internal/stalls/reviewidle.go:44): review agent; (7) PR open with no round under way, the gap between builder and review agent: conductor, waits on CI while a check is pending, else on a review agent; (8) no build, or a build whose agent has gone: conductor, waits on a clash (stalls' rule), else the hold line's why as written, else a builder.
Where a row says conductor and none runs, or says review agent and none is live, the owner is the conductor, else the lead.
For an epic: the user for what `waits` gives as theirs; the lead for a split parent (waits on its open children), an open depends_on, no stories planned, no stories left, and a draft the lead sets active; else its conductor, else the lead.
An owner that turns on herdr's list when the list was not read is 'not known' with the reason, never a guess.
Export what is needed of stalls' conductor, started and clashes rather than copy them.

**Done when:**

1. TestOwnerWalk takes one story from blocked through ready, building, PR open, the gap, under review, findings sent, passed, in the merge queue and waiting on the user, and checks the owner and the wait at each step, by name. It goes red if any row of the table is removed or two rows swap.
2. TestOwnerEveryState runs every combination of status, kind, builder state, review state and PR state, and fails on any with no owner, naming it; only an unread agent list may give 'not known', and then with its reason.
3. Each row that needs a conductor or review agent is run with it gone too, and falls to the next owner. It goes red if a dead conductor still owns work.
4. The epic rows have a case each, a split parent and an epic with no stories among them.
5. `go test -v ./internal/layers/` passes. The PR quotes the FAIL line of each mutation.
6. A test gives a story and an epic of one slug different owners. A stacked story with an open parent is its builder's. A PR the user queued is not the user's. A check that turns red after the review passed gives the failed check as the wait. A PR merged by hand waits on reconcile. Each goes red when its row goes.
