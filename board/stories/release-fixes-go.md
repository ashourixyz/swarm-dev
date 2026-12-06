---
kind: code
status: blocked
epic: port-release-gates
port: true
depends_on: [patch-rules-go, port-board-readers]
needs: patch-rules-go: Deps and NonFixRule for the memo key; the epics this one waits on (port-board-readers): this epic is planned ahead of them, so every story waits until they land
touches: [internal/release/fixes.go, internal/release/fixes_test.go, internal/release/testdata/fixes.json]
estimate_lines: 280
easy: false
---

# Go that nothing runs yet: release_fixes with its memo and origin read, and release_changes' failed: line

Needs patch-rules-go: Deps and NonFixRule, which the memo's key carries. It takes the patch gate as a function value of NonFixChange's type, so it does not wait for patch-walk-go; the two switch stories pass NonFixChange in. Ports from bin/lib/board.sh: origin_nwo (:742; .swarm/origin-repo as `<origin URL> <owner/name>`, read while the URL matches and the name is lower-case owner/name, else one gh repo view --json nameWithOwner through iface.CodeHost under the same deadline rule as the patch gate's gh call, nameWithOwner lower-cased as its json helper does, written only when .swarm/ exists and the URL has no blank); release_memo (:766; .swarm/release-memo: epoch seconds, then `rule<N> <repo> <sha> <sha> <board rel>`, then the answer; NON_FIX_RETRY 300 s through the clock; written to a temp file and renamed over, as today); release_fixes (:788) and release_changes (:803: on a failure a last line `failed: <why>`, exit 1). The Go test reads memo and origin-repo files from bytes the bash wrote, recorded into internal/release/testdata/fixes.json, and checks the Go writes the same bytes, so an old session's bash and the Go read each other's. A memo 300 s old or under another rule is not read; a failure is not memoed; a board outside the repo skips the origin read.

**Done when:**
- `go test ./internal/release/` passes, with the read and write cases against the bash's recorded bytes. On a worktree copy without .git each break fails a case, quoted in the PR: a memo read at 300 s old; a failed answer memoed; the origin cache read for a changed URL. `go test ./internal/layers/` passes.
