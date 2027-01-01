---
kind: code
status: blocked
epic: gh-api-switch
depends_on: [wait-github]
needs: wait-github (ghrate's test of a rate-limit refusal, and .swarm/gh-graphql-spent)
touches: ["internal/review/threads.go:ThreadsReader", "internal/prqueue/threads.go:threadsPass, PRThreads and threadsStep", "internal/prqueue/review.go:ReviewLines and HeadWakes", "internal/prqueue/prs.go:the unmerged exit", "cmd/swarm/lead_heads.go:the Threads reads", "docs/reference-lead.md:the unread: and unmerged: lines"]
estimate_lines: 150
easy: false
---

# wait --lead does not wake the lead for threads a spent budget hides

Needs from wait-github: internal/ghrate's test of a rate-limit refusal, and the reset it writes to `.swarm/gh-graphql-spent`.

When GraphQL is spent, the heads pass cannot read review threads. wait --lead then prints `unread:` and sends the lead to `gh auth status` (internal/prqueue/review.go:62), and an `unmerged:` line changes its exit to a command that fails for the same reason (internal/prqueue/threads.go:225-233, prs.go:317).

- ThreadsReader (internal/review/threads.go:145) gives a typed error for such a refusal, with the reset. Any other failure is the error it is now.
- For that error, a pass prints no new `merge:`, `unread:` or `unmerged:` line for the PR. A `merge:` or `unmerged:` line the lead has already seen stays as it was, so nothing wakes the lead again after the reset.
- The pass says on stderr, once for each reset: `not checked: <n> PRs' review threads, until GitHub's GraphQL budget resets at <time>`. Keep the reset last said in one file beside the threads file.
- The first pass after the reset reads the threads and prints what is true. The read made again just before a `merge:` line follows the same rule.
- Threads that were not read never count as none open.
- Docs: the `unread:` and `unmerged:` lines in docs/reference-lead.md.

**Done when:**

- A test: with GraphQL refused, two heads passes print no `merge:`, `unread:` or `unmerged:` line for a green PR, and the `not checked:` line once. The pass after the reset prints `merge:`. Treat the typed error as no open thread and it goes red.
- A test: a `merge:` and an `unmerged:` line already in the seen file wake nobody during the refusal or after the reset. Drop either line from the seen file and it goes red.
- A failure that is no rate limit still prints `unread:`, and changes the `unmerged:` exit as it does today.
