---
kind: code
status: ready
fix: true
depends_on: []
touches: [internal/review/redruns.go, internal/review/redruns_test.go, cmd/swarm/red_runs.go, cmd/swarm/red_runs_test.go, internal/brief/review_handoff.go, internal/brief/review_handoff_test.go, internal/brief/rules.go:MutationRule, internal/brief/rules_test.go, internal/brief/review_gates.go:round start, docs/reference-review-before-closing.md:red runs, docs/reference-building.md:red runs]
estimate_lines: 150
---

# A red run is pushed once and closed as soon as it has gone red

Issue: https://github.com/ashourixyz/swarm-dev/issues/3170

**Scope:**

A red run is a do-not-merge PR that shows a new test going red. It runs the repo's whole CI on every push, and stays open until the story's own PR passes review. On one board these PRs took 11% of the sampled CI minutes, and one branch ran 31 times.

- **The builder.** Its brief says, in one line: once a red run's target check has gone red, push nothing more to that branch.
- **The review agent.** At the start of each round, not only after a pass, it closes each open red run of the story whose checks have finished with at least one failed. `swarm.sh _red-runs <slug> <PR URL>` (internal/review/redruns.go) does the closing today: give it that mode, and keep its rules on which PRs are the story's red runs. The close after a pass stays, for what is still open then.
- A red run with checks still running, with every check green, or whose checks cannot be read stays open in the early pass. That is no `not closed:` line and no record: the later pass has it.
- The comment on a PR closed early says that its red was seen and names the failed checks and the story's PR. It must not say that the PR passed. A closed PR keeps its runs' links, so the proof stays readable.
- Not in scope: the issue's third, optional ask (`workflow_dispatch` with no PR).

**Done when:**
- Tests over stand-in gh answers: a red run that has gone red is closed in the early pass, with the comment above; one still running, one all green and one unread are left open and recorded nowhere; another story's red run is never closed.
- A test holds the review agent's brief to running the early pass at the start of each round, and one holds the builder's brief to its line.
- Each has a break that turns it red, listed in the PR.
- docs/reference-review-before-closing.md says when a red run is closed, in both passes.
- The PR says `Fixes #3170`.
