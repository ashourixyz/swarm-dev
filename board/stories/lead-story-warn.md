---
kind: code
status: ready
depends_on: []
touches: [internal/boardpr/, bin/lib/board.sh:board-pr open]
estimate_lines: 120
easy: false
---

# board-pr open warns when the lead adds a code story no plan produced

https://github.com/ashourixyz/swarm-dev/issues/1702, ask 3. A lead wrote a nine-repository build's stories by hand, outside /plan-epic, and nothing noticed.

When `swarm.sh board-pr open` sees a new `kind: code` story file in its PR that no `/plan-epic` or `/plan-hld` run wrote (no `scope-<epic>` or plan record names it), print a warning on stderr naming the story and `/plan-epic` as the way to plan it. Do not warn for a `kind: lead` story, a story with `fix: true`, or a story whose body links a GitHub issue it was filed from. Warn, never refuse: filing fixes from issues by hand is normal.

**In Go:** new logic lands in Go, as a binary entry under `cmd/swarm/` with its marker in `bin/ported/` and its rules in a package under `internal/`; the bash it touches keeps only the call, as AGENTS.md asks while the port runs.

**Done when:**
- A test where a board PR adds a plain code story prints the warning; one that adds a lead story, a fix: true story, or a story linking an issue prints none.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.
