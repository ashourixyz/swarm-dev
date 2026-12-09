---
kind: code
status: ready
fix: true
depends_on: []
touches: [internal/droppedlines/, bin/lib/merge.sh:dropped-lines hold]
estimate_lines: 200
easy: false
---

# The dropped-lines check stops holding PRs whose drop is intended

`swarm.sh optimise` on 2026-12-09 found that 16 of the 39 dropped-lines holds that ended in the last 30 days ended in a hand merge after the PR's answer, with no commit after the hold: the user judged them false, and together they waited 5,501 minutes. One was https://github.com/ashourixyz/swarm-dev/pull/1649 (panes-py-delete), held for 7 lines of `bin/lib/agents.sh`'s header that described `bin/lib/panes.py`, the file the PR deletes; its builder showed that restoring and removing the lines again does not clear the check.

Read the answers of those 16 PRs (their "Dropped base lines" sections) and find what the check flags that it should pass: for example, lines that only describe a file or function the same PR deletes, or lines the PR moves rather than drops. Make the check pass those cases, and keep holding a real drop of main's content. The rules go in Go.

**In Go:** new logic lands in Go, as a binary entry under `cmd/swarm/` with its marker in `bin/ported/` and its rules in a package under `internal/`; the bash it touches keeps only the call, as AGENTS.md asks while the port runs.

**Done when:**
- The PR names the kinds of false hold found among the 16, with one PR for each kind.
- A test for each kind passes it, and a test with a real drop of main's lines still holds.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.
