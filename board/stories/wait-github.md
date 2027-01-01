---
kind: code
status: ready
epic: gh-api-switch
depends_on: []
touches: [internal/ghrate/limited.go, "internal/reconcile/build.go:RateLimited and buildRateLimit", "internal/bgtasks/bgtasks.go:waitWords", cmd/swarm/wait_github.go, "cmd/swarm/merge_front.go:start", "cmd/swarm/review_threads.go:the host", "cmd/swarm/pr_ready.go:prReady", "cmd/swarm/review.go:the host", "internal/review/ready.go:AfterPass", "internal/review/gates.go:ThreadsGate", "internal/brief/review_handoff.go:Handoff", internal/brief/testdata/, "commands/swarm.md:Your own story merges", "docs/reference-merging.md:Merging, the rate limited line", "docs/reference-building.md:Review bots' threads"]
estimate_lines: 220
easy: false
---

# A command GitHub's limit stops says when to run it again, and wait-github waits for that

`gh pr merge`, `gh pr ready`, the review threads and the merge queue have no REST form. When GraphQL is spent, merge refuses with `gh cannot read`, `_review-threads` and `_pr-ready` fail, and the review agent stops for the lead (internal/review/gates.go:76-88, internal/brief/review_handoff.go:115).

A wait inside those commands is unsafe: a push, a release freeze or a new lead during the wait would go unseen. So the command stops at once, and the caller waits and runs the whole command again, with every check fresh.

- internal/ghrate gets one test of a refusal: a gh run that failed with `rate limit` on stderr. Move reconcile's (internal/reconcile/build.go:49-60, :176-188) there and have reconcile call it, so there is one. A secondary limit (`secondary rate limit`) asks for a pause and is no spent budget, as internal/merge/queued_rate.go:21-23 has it: the test tells the two apart, and only a spent GraphQL budget writes the mark or prints the line below.
- On a GraphQL refusal, write its reset (epoch seconds) to `.swarm/gh-graphql-spent`. Do not take it from `gh api rate_limit`: on 2026-12-31 that read showed 3,247 points left while GraphQL refused every call, since GitHub kept two GraphQL counters for the login, each with its own reset. Write 5 minutes from now first, with no gh call, then ask `gh api graphql` for `rateLimit{remaining resetAt}`, which still answers when spent, up to 3 times, and take the first answer with 0 left. With none, or a reset over 61 minutes ahead, the 5 minutes stand. Give the two steps a function each, since the shim uses the first alone. A mark is never moved earlier while it is still ahead.
- A CodeHost wrapper notes such a refusal as gh runs. `merge`, `_review-threads` (both forms), `_pr-ready` and `review` use it. When one of them ends with an error after a refusal was noted, its last line is `rate limited: GitHub's GraphQL budget resets at <time>; run swarm.sh wait-github in the background, then run this command again`. Exit codes, and every line printed today, stay.
- `swarm.sh wait-github` waits until the time in `.swarm/gh-graphql-spent` has passed, prints one line, and exits 0. With no mark, or one in the past, it exits 0 at once. A mark over 61 minutes ahead is no mark, here and for every reader. It makes no GitHub call, and sleeps with the context so TERM ends it. Add it to `waitWords` (internal/bgtasks/bgtasks.go:52).
- The review brief: on a `rate limited:` line, run `wait-github` in the background, then the same command once more from the start. It is no failure to read and no stop note. After a fourth such line for one command, stop as today. Update internal/brief's golden files. commands/swarm.md § Your own story merges says the same for the lead.
- The drive runs `review --head` in line (internal/drive/plan.go:223, cmd/swarm/drive.go:1005). It must not wait: the command ends at once, and the held pass keeps its record for a later tick.
- `AfterPass` (internal/review/ready.go:194-216) also refuses as moved when the threads read names a head other than the one it checked.
- merge's own wait in the queue (internal/merge/queued_rate.go) stays as it is. No merge check moves or changes.
- Docs: docs/reference-merging.md § Merging and docs/reference-building.md § Review bots' threads.

**Done when:**

- A test for each of merge, `_review-threads`, `_pr-ready` and `review`, with a stub gh that refuses GraphQL with gh's own words: it ends at once with today's exit code and the `rate limited:` line last. A failure that is no rate limit prints no such line. Drop the wrapper at any one of them and its case goes red.
- A test: merge refused midway, after its first read passed, prints the line too, and a second run reads the PR's head again.
- A test of the mark: the 5 minutes are on disk before the first `rateLimit` call; an answer with room twice and then 0 left gives that answer's reset; three with room leave 5 minutes; a reset 2 hours ahead leaves 5 minutes. Read `rate_limit` instead and it goes red. A secondary-limit error writes no mark and prints no `rate limited:` line.
- A test of `wait-github` with a fake clock: it ends just past the mark, at once with none, and on TERM before it. Its stub gh sees no call.
- A drive test: a held pass whose review is refused leaves the held record in place, ends the tick, and frees the drive's pid file.
- A test: a threads read that names a new head leaves the draft unmarked.
- The brief's golden files carry the rerun step.
