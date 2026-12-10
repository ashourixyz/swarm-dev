---
kind: code
status: ready
fix: true
depends_on: []
touches: [internal/next/, internal/drive/, cmd/swarm/drive.go]
estimate_lines: 150
easy: false
---

# next names an active epic with no stories left, and the drive finishes it under a grant

On 2026-12-10 the epic helpers-ci-gate-switch stayed `active` after its last story left the board, and held every port epic after it, while `next` printed only `wait conduct-port-next`. The lead found it by tracing depends_on and ran `swarm.sh finish` by hand (https://github.com/ashourixyz/swarm-dev/pull/1768). Another swarm-dev user's lead loop has a standing step for it ("an active epic with no stories left is checked against its Done when and finished if done").

In Go: `next` prints `finish <epic>: no story left on the board` for an active epic with no stories and no conductor at work, ahead of any `wait` line. The drive runs `swarm.sh finish <epic>` on it only when the epic's HLD grants `epics` or `lead_epics = on`; otherwise the line waits for the lead, who checks the Done when.

**Done when:**
- A fixture board with an active epic and no stories gets the `finish` line from `next`, before its `wait` line.
- Under an `epics` grant a drive tick runs finish for it; with no grant it does not.
- An epic with a story left gets no such line.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.
