---
kind: code
status: ready
fix: true
depends_on: []
touches: [internal/drive/, cmd/swarm/drive.go]
estimate_lines: 150
easy: false
---

# The drive collects a reported conductor that holds nothing open

`next` prints `idle: conductor <name> has reported (<time>), exit: collect it` (internal/next/front.go:111), and nothing acts on it: the lead runs `swarm.sh close <conductor>` by hand. On 2026-12-10 this board's `next` listed 11 such lines, some from 2026-10-28, and `next` refused to start the backlog conductor until the lead collected the old one ("no conductor started: conduct-backlog-… has reported; collect it first"). Another swarm-dev user's lead loop has a standing step for it ("a reported conductor is collected").

On each tick of `wait --lead`'s drive (cmd/swarm/drive.go), close a reported conductor whose epic has no open story PR, no open finish PR, and whose pane holds no running turn, as `swarm.sh close <conductor>` does, and log one line for it. Leave any other reported conductor alone and keep its `idle:` line.

**Done when:**
- A drive tick with a stubbed reported conductor holding nothing open closes it and logs the close.
- A reported conductor with an open story PR or finish PR is left open, and its `idle:` line stays.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.
