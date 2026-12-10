---
kind: code
status: ready
fix: true
depends_on: []
touches: [internal/next/, internal/drive/, cmd/swarm/drive.go]
estimate_lines: 180
easy: false
---

# next lists every epic that can start and has no conductor, and the drive starts them under max_load

On 2026-12-10 port-board-readers had 15 startable stories (`swarm.sh unblock --startable port-board-readers`) and no conductor, while `next` printed only `wait conduct-port-next`: it names one step. The lead started its conductor by hand. Another swarm-dev user's lead loop has a standing step for it ("a ready story with no build gets … swarm.sh conduct <epic> when its epic has no conductor").

In Go: `next` prints one `conduct <epic>` line for each active epic with a startable story and no conductor, not only the first. The drive starts their conductors one per tick while the load per core is under `max_load` (or always when `max_load` is off), and logs each start.

**Done when:**
- A fixture board with two such epics gets two `conduct` lines from `next`.
- A drive tick starts one conductor per tick, and none while the load is over `max_load`.
- An epic whose conductor runs gets no line.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.
