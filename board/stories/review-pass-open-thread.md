---
kind: code
status: ready
fix: true
touches: [bin/lib/board.sh:mark_review, internal/review/ready.go:AtMerge, cmd/swarm/pr_ready.go, internal/review/ready_test.go, tests/review_test.sh]
estimate_lines: 180
---

# Re-read review-bot threads when a passed PR is marked reviewed and when it merges, so a thread opened after the pass sends it back as a round

Fixes https://github.com/ashourixyz/swarm-dev/issues/2204.

#1980 (v0.46.0) reads a PR's open review-bot threads at the moment of the pass: the review agent's last gate runs `swarm.sh _review-threads`, and `_pr-ready` reads them again before it marks the PR ready (internal/review/ready.go:199-207, `ThreadsReader.Open`). #2151 (v0.48.0) has the lead's `merge:` line read them again when it prints. Nothing reads them between the pass and the merge. `swarm.sh review --head` (`mark_review`, bin/lib/board.sh) marks the story reviewed without a thread read, and merge's own head check, `_pr-ready --merge` (`review.AtMerge`), checks only that the head did not move. So a bot that posts its thread after the pass, or a pass whose read raced the bot, reaches the merge with the thread open. A ruleset that requires resolved threads then refuses it with GitHub's own words ("To use administrator privileges ... add the `--admin` flag"), which names no thread, and the story sits in review. That is what happened on GovAIUnit/cv-sift#107 (pass on bdc1969, a real doc finding left open), four times in one week, under `merge = human` with an HLD `merge` grant.

Read the open bot threads again at both later points, with the same `ThreadsReader` and the `bot_logins` setting:
- `review --head` refuses to mark the story reviewed while a bot thread on the head is open, naming each thread (`ThreadsWhy`), and so does a failed read of them. The refusal says to send them to the builder as a round, as the review agent's last gate does.
- `_pr-ready --merge` (`AtMerge`) holds the merge the same way, with a `held: open review-bot thread: <path:line>: <text>` line, before swarm.sh merge asks GitHub. The review agent and the lead then get a named thread, not GitHub's `--admin` message.

A thread a person opened holds nothing, as today.

**Done when:**
- A ready_test.go case: a PR whose threads were clean at the pass, then a bot thread opened; `AtMerge` returns a held result naming that thread's path and line. Falsified by reverting: it returns ready.
- A ready_test.go case: the thread read fails; `AtMerge` holds, naming the failed read.
- A tests/review_test.sh case: `swarm.sh review --head <sha> <PR URL>` with one open bot thread exits non-zero, names the thread, and leaves the story's status as it was. With only a person's open thread, it marks the story reviewed.
- The PR body says why the pass-time read alone let cv-sift#107 through (from that PR's thread and pass times if they can be read, else as the race described here).
