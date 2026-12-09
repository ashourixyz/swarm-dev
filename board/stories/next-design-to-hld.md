---
kind: code
status: ready
depends_on: []
touches: [internal/next/, bin/lib/lifecycle.sh:next idle lines]
estimate_lines: 120
easy: false
---

# next says to write a design as an HLD when one sits outside docs/hld/

https://github.com/ashourixyz/swarm-dev/issues/1702, ask 4. A design existed only as a page in the lead's notes, never as an HLD, so the planning chain never started and the lead wrote stories one at a time.

When the board's own folder holds a markdown file that reads as a design (a heading or front matter that says design, HLD or architecture, outside docs/hld/, epics/ and stories/), and no HLD names it, `next` prints an `idle:` line naming the file, with the exit `/hld <title>, then agree it`. Only the board's own files are read, never the lead's private notes.

**In Go:** new logic lands in Go, as a binary entry under `cmd/swarm/` with its marker in `bin/ported/` and its rules in a package under `internal/`; the bash it touches keeps only the call, as AGENTS.md asks while the port runs.

**Done when:**
- A test with a design file outside docs/hld/ prints the idle line naming it; once an HLD links the file, it prints nothing.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.
