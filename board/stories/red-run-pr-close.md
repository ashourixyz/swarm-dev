---
kind: code
status: later
depends_on: []
touches: [internal/review/, bin/lib/build.sh:review pass]
estimate_lines: 140
easy: false
---

# A passing review closes its story's do-not-merge red-run PRs

https://github.com/ashourixyz/swarm-dev/issues/1693. A builder can show a new test going red by pushing the break to a separate do-not-merge branch with its own draft PR. Nothing in swarm-dev closes those PRs: on one epic, three such draft PRs stayed open after their stories merged, and the lead closed them by hand.

When a review agent passes a story, close the story's open red-run PRs (open PRs from branches `story/<slug>-red*`, or ones the story's PR body links as red runs), each with a comment naming the passing PR. If it cannot close one, list it in the conductor's report under For the lead.

**In Go:** new logic lands in Go, as a binary entry under `cmd/swarm/` with its marker in `bin/ported/` and its rules in a package under `internal/`; the bash it replaces keeps only the call, as AGENTS.md asks while the port runs.

**Done when:**
- A test with a passed story and an open `story/<slug>-red` PR closes that PR with the comment, and leaves another story's red PR alone.
- A test where the close fails lists the PR in the report.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.
