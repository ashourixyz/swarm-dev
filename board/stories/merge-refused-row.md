---
kind: code
fix: true
status: ready
depends_on: []
touches: ["internal/brief/review.go:a refused merge", "internal/next/waititem.go:the refused merges", "internal/next/waiting.go:items", "internal/next/waitage.go:the refused merges", "internal/notify/item.go:the kinds", "cmd/swarm/status_waits_test.go:a refused merge", "docs/reference-building.md:a refused merge", "docs/reference-merging.md:a refused merge"]
estimate_lines: 200
easy: false
---

# A merge that waits for the user's yes, since Claude Code refused it, is on the needs-you list

On 2027-01-01 Claude Code's auto mode refused two review agents' `swarm.sh merge`. Each stopped with a note in `.swarm/reviews/<slug>.stop.md`, and its conductor told the lead. Both PRs then waited on the user for hours, and `swarm.sh waits` and status showed neither: their list reads the board, the merge holds, questions and logins, and a refused merge is in none of them.

- The review agent's brief gets a rule for it: when Claude Code denies its merge, it runs nothing in its place and writes its stop note as now, with one more line, `needs-user: merge refused by Claude Code: <the reason it gave>`. A stop the swarm can act on never gets that line.
- WaitItems gives one item for each such note whose story is still on the board with an open PR: `refused merge: <slug> <PR URL>, Claude Code refused the swarm's merge, so it waits for your yes`, with the note's time as its age and what the story holds up. Read the note and the board alone: no gh call.
- The note counts at any head, since a builder that merges the base in does not change the answer. The item goes when the story leaves the board, or when a new review agent starts, which already clears the note.
- A PR that also has a merge row keeps one row, this one.
- It notifies at once, as a question does. Its key has no head in it, so a PR that merges the base in five times while it waits notifies once.
- Write nothing in the brief or the docs that tells an agent how to get past a refusal. The answer is the user's.
- Docs: where the list's rows are named, and the review agent's stops.

**Done when:**

- A test: with a stop note that has the `needs-user:` line, status and `swarm.sh waits` each give one row with the PR, the reason's words and the age. Leave the notes out of WaitItems and it goes red.
- A test: a stop note with no such line gives no row, and so does one whose story has left the board. Drop either check and it goes red.
- A notify test: the same refused merge at two heads is sent once. Put the head in its key and it goes red.
- A brief test holds the rule's line, and that the words after `needs-user:` are the ones WaitItems reads.
