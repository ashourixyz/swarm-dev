---
kind: code
status: ready
fix: true
depends_on: []
touches: [internal/merge/gate.go:base verdict, internal/merge/mainpoll.go:base verdict, internal/merge/rules.go:check-runs reads, internal/merge/testdata, internal/merge/gate_test.go, internal/merge/mainpoll_test.go, cmd/swarm/lead_bases.go, docs/reference-merging.md:red base]
estimate_lines: 120
---

# A failed Dependabot update does not turn a base red

Issue: https://github.com/ashourixyz/swarm-dev/issues/3205

**Scope:**

- When a Dependabot update job fails, GitHub adds a failed check run named "Dependabot" to the base's head commit. `swarm.sh merge` reads every check run there when the base requires none (RedBaseRequired, internal/merge/redbase.go), so it refuses every PR, the one that fixes that package too, and no fix-main story is written.
- Leave that check run out of the base's verdict, in the one place where the base's check runs are read, so that merge, `wait --lead`, `next` and the fix-main run all agree. Find that place first: the function names in `touches` are the lead's guess.
- Tell the job by more than its name, or a repo's own failing job named "Dependabot" would be skipped too. A Dependabot update runs from GitHub's own workflow at `dynamic/dependabot/dependabot-updates`. Look up in GitHub's docs, and in a real answer, which field of the check run, its suite or its workflow run says so, and use one that needs no extra call per check run if there is one.
- If the base's rules require a check that this is, it still counts. If the read that tells is unanswered, it still counts: the gate fails closed.
- A base whose only check run is that one reads as it would with none.
- A PR's own head is not changed by this story.

**Done when:**
- A test at the level of the shared read, over a recorded or faithful check-runs answer: a failed Dependabot update beside green CI gives a green base; a failed CI job beside it gives red, and names only the CI job; a repo's own job named "Dependabot" that fails gives red; a required one gives red; an unanswered read gives red or an error, never green.
- One test shows merge no longer refusing, and one shows `wait --lead` printing no `main-red:` line, for the first of those cases.
- Each case has a break that turns its test red, listed in the PR.
- docs/reference-merging.md says in one or two lines which check run is left out and why.
- The PR says `Fixes #3205`.
