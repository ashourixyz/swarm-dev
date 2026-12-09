---
kind: code
status: later
depends_on: []
touches: [internal/review/, bin/lib/build.sh:review-agent worktree, docs/reference-planning.md:one repo per story]
estimate_lines: 180
easy: false
---

# A story with PRs in two repos gets every PR reviewed, or is split at planning

https://github.com/ashourixyz/swarm-dev/issues/1694. A story opened PRs in two repos with the same change (a template repo and an app rendered from it). The review agent reviewed only the PR in the story's own repo, since review-agent refuses a PR that is not in the story's worktree, and the conductor handed both PRs to the owner with the second one unreviewed.

Pick one and say which in the PR: give review-agent a worktree per repo so it reviews every PR the story opened; or have planning refuse a story whose touches span two repos and ask for one story per repo. Either way, a conductor's report must name any PR of a story that was handed over unreviewed.

**In Go:** new logic lands in Go, as a binary entry under `cmd/swarm/` with its marker in `bin/ported/` and its rules in a package under `internal/`; the bash it replaces keeps only the call, as AGENTS.md asks while the port runs.

**Done when:**
- A test with a story holding PRs in two repos either reviews both (two review rounds, both PRs passed) or, at planning, refuses the story naming both repos.
- A test where a PR is handed over unreviewed shows it named in the report.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.
