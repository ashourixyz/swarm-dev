---
kind: code
status: ready
fix: true
depends_on: []
touches: [internal/scarreview/, cmd/swarm/scar_review.go]
estimate_lines: 200
easy: false
---

# _scar-review matches a note to the docs by the commands and settings it names

https://github.com/ashourixyz/swarm-dev/issues/1691, comment of 2026-12-10. On 0.43.0, `_scar-review` marked no note covered across CLAUDE.md and three memory stores, and its 2 unclear ones were false matches on a PR number two notes shared. By hand the reporter found 6 notes that 0.43.0's docs cover, each with a file:line: shipping flags off, finishing emptied epics, `combined into #n` keeping stories in review, `finish` moving the epic to `done/`, the leading "the" in touches parts, and the FAIL-line rule for PR bodies. The check matches a note to a fix only by PR number, and most notes cite none. This board's upgrade on 2026-12-10 showed the same: 0 covered, 3 unclear, 7 still needed.

Also match on behaviour: take the `swarm.sh` commands, flags and setting names a note quotes, find the docs lines that changed since the old version and name them, and list each such note as `check:` beside those lines (file:line), leaving the call to the lead. A PR-number match still counts, but two notes sharing one PR number is not a match on its own.

**Done when:**
- A fixture note quoting `swarm.sh finish` with no PR number is listed `check:` beside a changed docs line that names `finish`.
- Two fixture notes that share only a PR number are not marked unclear for that alone.
- A note whose command no changed docs line names stays `still needed`.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.
