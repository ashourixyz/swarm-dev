---
kind: code
status: ready
fix: true
depends_on: []
touches: [internal/finish/, bin/lib/merge.sh:finish, internal/leadqueue/]
estimate_lines: 160
easy: false
---

# finish refuses an epic whose story PR is open, and wait --lead names a PR the queue dropped

On 2026-12-09 the user said https://github.com/ashourixyz/swarm-dev/pull/1649 had merged. The lead ran `swarm.sh finish helpers-panes` on that word, in https://github.com/ashourixyz/swarm-dev/pull/1677. In fact the merge queue had dropped 1649 at 15:31, when TestAgentStatusAnchors failed against main's newer code in the merge group. `finish` did not check, and nothing told anyone the queue had dropped a PR the user had queued by hand.

Put both rules in Go. `finish <epic>` reads each of the epic's story PRs and refuses, naming them, while one is open. `wait --lead` prints one line for an open story PR that the merge queue dropped, when no `swarm.sh merge` waits on it.

**Done when:**
- `finish` on an epic with an open story PR refuses, names the PR, and opens no board PR; with every PR merged it finishes as now.
- `wait --lead` prints a dropped-from-queue line for a stubbed PR whose last queue event is a removal and that no merge waits on, and prints none when a merge waits on it.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.
