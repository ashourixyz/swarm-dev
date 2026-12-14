---
kind: code
status: ready
fix: true
risk: high
touches: [bin/lib/merge.sh:merge_pr, bin/lib/build.sh:review_handoff, internal/sections/flow_merges.go:hold kinds, tests/merge_test.sh:review required, tests/merge_fixture.sh:review required stub, tests/review_handoff_gaps_test.sh:held no stop note]
estimate_lines: 160
---

# Hand a PR to its owner when GitHub refuses the merge only for a required review

Fixes https://github.com/ashourixyz/swarm-dev/issues/2098. Brought into v0.48.0 by the user on 2026-12-14, as a fix to bash in place. port-merge picks it up: the lead adds a keep line to merge-refuse-red-base's Done when once this merges.

On a repo whose branch protection needs an approving review, a review agent under an HLD `merge` grant runs `swarm.sh merge`. `merge_pr` runs `gh pr merge` (bin/lib/merge.sh:1954), which fails with GitHub's `--admin` hint. `merge_pr` reports it as `merge: gh pr merge failed: ...` (:1959, `merge_fail` at :724). The review brief then writes a stop note (bin/lib/build.sh:1797-1805), so a passed PR reads as a failed review.

1. Before :1959, when the failure says `REVIEW_REQUIRED` or names `--admin`, call `merge_fail` with a `held:` line: `held: <PR URL> (the repo requires an approving review); the user merges it`, with `hold=review`. Add `review` to the hold kinds at :722 and internal/sections/flow_merges.go:37. Never pass `--admin`.
2. In `review_handoff` (:1797-1798), a `held:` refusal sends no stop note: the agent ends its round as passed, and the owner's `merge:` row (internal/prqueue/review.go:109-135) shows the PR.

It is risk: high because it changes what a merge refusal means.

**Done when:**
- A tests/merge_test.sh case, with a gh stub in tests/merge_fixture.sh that fails `gh pr merge` with the `--admin` hint: `swarm.sh merge` prints the `held:` line with "the repo requires an approving review", exits non-zero and merges nothing. Falsified by removing the match: the old `gh pr merge failed` line comes back.
- A case: any other `gh pr merge` failure still prints `merge: gh pr merge failed: ...`.
- No call in bin/ passes `--admin` to `gh pr merge`; the test checks the stub never saw it.
- A tests/review_handoff_gaps_test.sh case: the brief says a `held:` refusal writes no stop note.
- docs/reference-merging.md names the new hold in its own sentence.
