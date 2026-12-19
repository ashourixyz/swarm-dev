---
kind: code
status: ready
fix: true
loop: true
depends_on: []
touches: [bin/lib/merge.sh:minor_note, bin/lib/merge.sh:merge_pr's minor_note call, internal/release/nonfix_rules.go:unlisted, internal/release/nonfix_rules_test.go, cmd/swarm/reader_nonfix.go, docs/reference-merging.md:§ Merging, docs/lead-by-hand.md:patch gate refusal, scripts/allow/stage-3/merge-lists-tests.md]
estimate_lines: 120
easy: false
---

# swarm.sh merge refuses a port story's PR that changes a tests/ file its touches do not name

`swarm.sh merge --release` refuses a patch when a `port: true` PR in it changed a tests/ file that its story's touches did not name at the base (internal/release/nonfix_rules.go, unlisted).
By then nothing can be done. The PR has merged, and its story file went with it, so there is no touches line left to mend.
It refused v0.48.2 over #2256 and v0.48.3 over #2387, and the user merged both release PRs by hand.
On main since v0.48.3, #2455, #2473, #2476 and #2483 have the same gap, by the lead's reading of the rule on 2026-12-19, so the next patch will be refused too.

Make the same check before the PR merges, when a board PR can still add the file to touches.
merge_pr already calls minor_note there, which prints a note for a story with neither `fix: true` nor `port: true` and refuses nothing.
Beside it, in this plugin's own repo only, merge asks the binary whether the PR changes a tests/ path that is not in its `port: true` story's touches at the base, by `unlisted`'s own rule, so the two can never disagree.
When it does, merge refuses before it enqueues, naming every such path and the way out: add them to the story's touches in a board PR, merge the base in, and run the merge again.
A `fix: true` story, a tests-only PR, a fix-main build and `--board` are let through, as the release gate lets them.
A read that fails refuses nothing: it prints a warning, and the release gate still stands behind it.

The release gate itself does not change, and gains no override.
That is patch-gate-accept's question, which stays `later`: its option 1 cannot work as written, as a merged story's file has left the board.

The bash is code not ported yet, under AGENTS.md's exception for a bug that breaks the swarm's own loop. The PR names merge-calls-swap or the port-merge story that picks the call up.

**Done when:**
- A merge of a `port: true` story's PR that changes two unlisted tests/ files refuses, names both and enqueues nothing. The same PR merges once the base's touches name them.
- A `fix: true` story, a tests-only PR, a `--board` PR and a PR in another repo merge as before, with no new line. Each has a test.
- One test gives the same PR to this check and to the release gate, and both name the same first path.
- A failed read of the diff or of the touches prints one warning and merges.
- Each refusal goes red with the check taken out, in a worktree copy without .git, and the PR quotes the FAIL lines.
- gofmt -l . prints nothing; go vet ./..., go test ./..., shellcheck and scripts/select-tests.sh --run pass.
