---
kind: code
status: ready
fix: true
depends_on: []
touches: [internal/next/, bin/lib/board.sh:unblock, bin/lib/lifecycle.sh:next idle lines]
estimate_lines: 150
easy: false
---

# next names a lead story whose dependencies have all merged, and what it holds

On 2026-12-10 the board had no startable work at a load of about 2 on 14 cores. The cause was the lead story ci-gate-after-switch. It was still `blocked` on ci-gate-switch, which had merged on 2026-12-08 as https://github.com/ashourixyz/swarm-dev/pull/1600, so it held the helpers-ci-gate-switch epic open, and every port epic after it waited: port-board-readers, port-release-gates, port-next and the rest. `next` printed only `wait conduct-port-next`. The lead found it by tracing `depends_on` by hand, and finished it in https://github.com/ashourixyz/swarm-dev/pull/1767.

In Go: `unblock` moves a `kind: lead` story to `ready` once every story it depends on has merged. `next` prints one line for each ready lead story, naming the epics that wait on it directly or through other epics, ahead of any `wait` line.

**Done when:**
- A fixture board with a lead story blocked on a merged story gets it moved to `ready` by `unblock`.
- `next` prints the lead story with the epics it holds, including one held through a parent epic, before its `wait` line.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.
