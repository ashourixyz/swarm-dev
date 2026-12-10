---
kind: code
status: ready
fix: true
depends_on: []
touches: [internal/report/, bin/lib/merge.sh:report deadline, bin/lib/agents.sh:swarms_read]
estimate_lines: 250
easy: false
---

# next and status finish their reads on a board with many repos, and say plainly when one was cut

https://github.com/ashourixyz/swarm-dev/issues/1774. On a board whose stories span about ten repos, `next` and `status` often hit their 30-second limit (`REPORT_SECONDS`) and skip reads. In one tick `next` printed `skipped (over 30 s): ci_gate age, gh pr list, gh repo view` and `status` printed `skipped (over 30 s): git fetch, git ls-remote, herdr agent list, Waiting on you, Next`. This board shows the same on 2026-12-10. A cut read drops the lines it feeds (an unlisted PR, a `queued:` PR with no review, a stacked build's state), and the only sign is the `skipped` line, so a lead reads "nothing to report" when the answer is "not checked". The GitHub budget was not the cause: about 3,800 core and 4,300 GraphQL calls were left.

In Go: run the per-repo reads (`gh pr list`, `git ls-remote`, `git fetch`) in parallel inside the one deadline, and keep each repo's answer for 90 seconds in `.swarm/`, so the next `next` or `status` reuses it rather than reading again. When a read is cut, the section it feeds prints `not checked: <what> (<read> cut at <n> s)` in place of its lines, not only the closing `skipped` line.

**Done when:**
- With ten stubbed repos whose `gh pr list` each takes 5 s, `next` finishes every read inside 30 s.
- A second `next` within 90 s makes no `gh pr list` call for a repo it already read, and one after 90 s reads again.
- A cut `gh pr list` makes the unlisted section print a `not checked:` line naming the read.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.
