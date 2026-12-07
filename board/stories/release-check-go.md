---
kind: code
status: blocked
epic: port-release
risk: high
port: true
depends_on: [release-docs-go, release-grant-go, release-merge-reads-go, py-exports-go, release-fixes-go, retro-gate-go, patch-rules-go, pr-contents-go, readers-exit]
needs: release-docs-go: Docs and Tag; release-grant-go: Grant; release-merge-reads-go: Base; py-exports-go: merge.PyInt and merge.SortedDumps; release-fixes-go: Changes; retro-gate-go: RetroDone; patch-rules-go: Deps, gitBound and the own rule; pr-contents-go: merge.Contents; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/release/check.go, internal/release/check_test.go, internal/release/testdata/check.json]
estimate_lines: 300
easy: false
---

# Go that nothing runs yet: merge --release's check of the version bump, with the retro split, the grant, the docs gate and the base-move check

Needs release-docs-go (Docs, Tag), release-grant-go (Grant), release-merge-reads-go (Base), py-exports-go (PyInt, SortedDumps); from port-release-gates: release-fixes-go (Changes, release_changes' contract, which takes the patch gate as a func), retro-gate-go (RetroDone), patch-rules-go (Deps, gitBound, own); from port-board-readers: pr-contents-go (merge.Contents). Listed for the user (carve-out): it ports the release check. Ports release_check, release_retro and release_moved (bin/lib/merge.sh:3655-3797) rule for rule, each refusal as bash prints it with MERGE_TARGET as given and the board-outside hand hint: the base against the answer the caller gives (base_for: base-port's internal/base, through the wiring); Base; plugin.json at the base and the head through merge.Contents (absent, unreadable). The compare as the Python at :3721-3731 does it, through internal/merge (a protected package internal/release may import), so no second copy of Python's typing: merge.Loads for both (a text that is not JSON, or JSON that is not an object, which .pop cannot take, reads as `cannot read .claude-plugin/plugin.json as JSON`; NaN and Infinity read as json.loads reads them); version popped from both; MAJOR.MINOR.PATCH as Python's re reads `\d+\.\d+\.\d+` (Go's `\p{Nd}+\.\p{Nd}+\.\p{Nd}+`, a constant pattern) on a str, its fields through merge.PyInt and compared as Python compares the tuples; the not-x.y.z and not-greater lines with merge.Repr for %r; the rest compared as merge.SortedDumps texts. The retro split (both ASCII x.y.z, as bash's [0-9] test has it, a minor by major.minor) with RetroDone and the retro line, else Tag (release-docs-go), then Changes read fresh (never the gh cache, as SWARM_GH_FRESH=1 has it) with the own-repo patch line or the other; the PR body (gh pr view --json body, bounded: contradictions); under merge = human Tag once and Grant; then Docs with its input struct. It returns RELEASE_BASE, RELEASE_VERSION, RELEASE_TAG and the pass lines. Moved: Base again; unchanged passes; else its `origin/<b> moved from <a> to <b> since the release check, so it runs again` line, then Check again. Unexported names start with check. Testdata recorded from the bash into internal/release/testdata/check.json.

**Done when:**
- `go test ./internal/release/` passes, each want as the bash gave it, on a git fixture with fixed dates and a fake CodeHost: a wrong base; each plugin.json refusal (absent, unreadable, not JSON, a JSON list, not x.y.z as a str, a number and null, not greater, more changed, true against 1); keys in another order and NaN on both sides (pass); a version in Arabic-Indic digits (Python's \d reads it; the retro split then refuses it); a minor with and without a done retro; a patch of fixes, with a non-fix, with fixes unreadable, with no tag on origin, with the tag off the base; merge = human with and without a grant; the docs gate passing and refusing; Moved unchanged and moved.
- On a worktree copy without .git each break fails a case, and the PR quotes the FAIL lines: the compare ignoring a changed key; SortedDumps replaced by Dumps (the key-order case); the patch read through the cache; Moved not running Check again.
- `go test ./internal/layers/` passes.
