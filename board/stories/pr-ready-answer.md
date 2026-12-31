---
kind: code
status: ready
depends_on: []
touches: [internal/review/readyanswer.go, cmd/swarm/ready.go, docs/reference-merging.md:Is a PR ready, commands/swarm.md:telling the user a PR is ready, AGENTS.md:The lead]
estimate_lines: 280
easy: false
---

# swarm.sh ready says whether a PR is ready, before anyone is told so

**Scope:**

A lead has told a user that a PR was ready or passed while a review thread was open or a fix was still under way, five times in six days in one user's log. AGENTS.md says to check three things first. One command should answer all three.

- Add `swarm.sh ready <PR URL>...`, read-only. For each PR it prints `ready: <url> <sha7>` or `not ready: <url> <sha7> (<why>; <why>)`, with every reason, and exits 0 only when all are ready.
- Not ready: closed or merged; a conflict with the base; a check not green on the head; an open review-bot or person's thread; a fix under way. Any read that failed is `not ready: ... (not checked: <what>)`, never ready.
- A fix is under way when the story's builder was told findings and the PR's head has not moved since, or when no review passed the current head. Neither applies to a PR with no story.
- Reuse the reads `_pr-ready`, `_review-threads` and merge's head check have. Add no second copy of a rule, and change none of theirs.
- `commands/swarm.md` and AGENTS.md tell the lead to run it before it calls a PR ready or passed, and to repeat its reasons when it is not.

**Done when:**
- A test for each reason, one with two reasons at once, one where a read fails, and one ready PR.
- Break each check in turn and its test goes red.
