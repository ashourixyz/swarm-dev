---
kind: code
status: ready
epic: work-list
depends_on: []
touches: ["internal/work/prs.go", "internal/work/prs_test.go", "docs/reference-models.md:The swarm's GitHub reads, the count", "docs/reference-models.md:Reads that wait for the reset"]
estimate_lines: 280
---

# Read each story PR's times, and its place in the merge queue, in few calls

Needs no other story.
Add internal/work/prs.go: one GraphQL query a page (first: 50) for a repo's open PRs through iface.CodeHost, shaped as QueueDropRead (internal/leadqueue/queuedrop.go:84) is, with its bound, page cap and `named` map, so a PR on another branch that a story's prs: lists is found too.
For each story PR it gives the URL, head, draft, in the merge queue or not, checks pending or red, and these times: opened (createdAt), the head commit's committedDate, the newest finished check (a CheckRun's completedAt, a StatusContext's createdAt) and the newest review's submittedAt.
Skip a review by the PR's own author: replying to a review thread makes one, and agents reply as the author.
Never read updatedAt, since a comment or a label moves it.
A fork's PR is no story's.
A PR that a story on the board names and that is not in the open list is read in one more batched query, for its state and mergedAt: one merged by hand leaves no line in events.tsv until reconcile runs.
A failed, cut or unreadable answer is an error that names the repo and why, never an empty list.
A PR with more checks or reviews than the query gives says so in its facts.
GraphQL alone has the merge queue, so there is no REST form: add the file to docs/reference-models.md under Reads that wait for the reset, and correct the count of lines that section's grep prints.
Nothing calls it until work-command.

**Done when:**

1. TestPRs reads a recorded-shape answer with synthetic PRs over two pages and checks every field of each. It goes red if the second page is dropped, a pending check reads as finished, or a fork's PR is kept.
2. Two answers that differ only in updatedAt, a comment and a review by the PR's author give the same times. It goes red if any of the three is read. 3. gh that fails, runs past its bound, answers with no repository or passes the page cap each gives an error naming the repo, and never an empty list with no error.
3. The query asks for no field it does not use, and the PR quotes its GraphQL cost from one run against this repo, made after `gh api rate_limit`.
4. The grep in docs/reference-models.md prints the number the doc states.
5. A PR the board names that was merged by hand gives its mergedAt, and a failed second query gives an error for those PRs alone.
