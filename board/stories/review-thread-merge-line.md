---
kind: code
status: ready
fix: true
touches: [internal/prqueue/threads.go, internal/prqueue/review.go, cmd/swarm/lead_heads.go, internal/review/threads.go:IsBot]
estimate_lines: 150
---

# Find why a merge: line came for a PR with an open review-bot thread on 0.47.2, and close the gap

Fixes https://github.com/ashourixyz/swarm-dev/issues/2140.

#1980 (in v0.46.0) holds a review pass while a review bot's thread is open, and holds the lead's `merge:` line on the heads pass's thread read (`_lead-pr-threads`, internal/prqueue/threads.go). On 0.47.2 a PR still reached the `merge:` line with an unresolved bot thread (the bot asked for proof nothing pulled 16 ECR repositories the PR deleted); `pr-ready-wait` caught it. So one of these lets an open thread through: the review agent's last gate (`_review-threads`) passing before the bot posted, the heads pass not reading threads for that item kind or reading a stale cached answer, a thread read that failed and was taken as none, or `IsBot` (internal/review/threads.go:122) missing the bot's author as GraphQL spells it.

Find which, from the code and #2140's account, and fix it there. Whatever the cause, the `merge:` line is the last thing the owner reads, so it re-reads the threads of the PR it names at the time it prints, and a failed read holds the line (as `_pr-ready` already does) rather than passing it.

**Done when:**
- A test reproduces #2140's path: a PR whose review passed with no thread, then a bot thread opened, then the heads pass; the `merge:` line prints `(held: open review-bot thread: ...)`. Falsified by reverting the fix: the plain `merge:` line comes.
- A test: the thread read fails (gh error) and the `merge:` line is held, naming the failed read, not printed plain.
- The PR body names the cause found, with file and line.
