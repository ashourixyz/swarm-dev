---
kind: code
status: ready
depends_on: []
touches: [bin/lib/reports.sh:findings]
estimate_lines: 150
easy: false
---

# swarm.sh findings leaves out new tests that came from a stacked parent's files

Out-of-scope finding on https://github.com/ashourixyz/swarm-dev/pull/1649 (rules-unchecked): 19 Go tests with no FAIL line in the PR body were from the stacked parents' files. rules-unchecked was the most frequent finding kind in the window (31 PRs). When a PR is stacked, findings should count only the tests the PR's own commits add, not those its parent branch brings.

**In Go (lead, 2026-12-09):** new logic lands in Go, as a binary entry under `cmd/swarm/` with its marker in `bin/ported/` and its rules in a package under `internal/`; the bash or Python it replaces keeps only the call. A fix to code the port has not reached yet may stay small and in place only when its PR names the port story or epic that picks it up, as AGENTS.md says.

**Done when:**
- A test with a stacked PR whose parent adds tests lists only the PR's own new tests as missing FAIL lines.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.
