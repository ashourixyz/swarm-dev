---
kind: code
status: ready
fix: true
loop: true
depends_on: []
touches: [internal/merge/reads.go:checks, internal/merge/head.go:headMode, internal/merge/poll.go, internal/merge/rules.go:ciItems, internal/merge/gate.go:comment, internal/merge/reads_test.go, internal/merge/head_test.go, internal/merge/poll_test.go, internal/merge/rules_test.go, internal/fixmain/clear_test.go, cmd/swarm/lead_bases_test.go]
estimate_lines: 280
easy: false
---

# A check's newest run decides, not an old failed or cancelled one

Needs nothing. Fixes https://github.com/ashourixyz/swarm-dev/issues/3089 and https://github.com/ashourixyz/swarm-dev/issues/3088. The PR body has `Fixes #3089`, `Fixes #3088`, so the merge closes it.

`judge` (internal/merge/reads.go) marks every failed check run red. GitHub keeps one check run for each workflow run, so an old failed or cancelled run still counts after a newer run of the same workflow passed. wait-pr then ends red, and `wait --lead` and `next` call the base red. A red already logged also never clears, since `ClearRed` reads `ciItems`, which has the same fault.

Add one helper that drops a check run when a newer workflow run replaced it, and use it in `checks` and `ciItems`:
- On a PR's head, a run is replaced only by a newer run of the same workflow file and the same event, with a check of the same name. On a base, the same workflow file is enough, whatever the event.
- A check with no Actions run (another app's) and a check of the same name in another workflow are never dropped.
- A newer `skipped` check replaces no failure. A newer run still going leaves the check waiting, never passed.
- An extra read of the runs happens only when something is red or waiting and a check's name repeats.
- A cancelled run with no newer run stays red: nothing says who cancelled it.

`superseded` in mainpoll.go keeps holding a pass while a newer run is going. Correct the comments in poll.go and gate.go that say the rollup is already the newest run of each check. This decides what may merge, so when a read fails or a run cannot be placed, keep the check.

**Done when:**
- A test for each line above, on a PR's head and on a base, and the two issues' own cases fail on main and pass here.
- A red logged for a cancelled run clears once a newer run of that workflow passed.
- No case that is red today for a check nothing replaced turns green; the PR says how that was checked.
