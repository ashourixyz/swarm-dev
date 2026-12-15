---
kind: code
status: blocked
epic: port-conduct
port: true
depends_on: [codex-run-go, readers-exit, port-story, port-merge]
needs: codex-run-go: iface.Codex, its Start, and internal/adapter/herdr/codex.go.; the epics this one waits on (readers-exit, port-story): this epic is planned ahead of them, so every story waits until they land
touches: [internal/layers/codexreview_test.go, internal/layers/testdata/codexreview/]
estimate_lines: 150
easy: false
---

# A Go check fails any code but codex-review that runs codex exec review

Uses codex-run-go's iface.Codex and its herdr adapter. This is the Go half of tests/epic_codex_test.sh's go_check (docs/port/tests.tsv: 'a Go test fails when anything but codex-review runs codex exec review'). New internal/layers/codexreview_test.go: it parses the module's Go files and fails when the codex program is started anywhere but internal/adapter/herdr/codex.go; when anything outside internal/codexreview calls iface.Codex's Start, or builds an argument list holding exec and review; and when the herdr Codex adapter is built anywhere but cmd/swarm/codex_review.go. So an unrelated command that runs the existing adapter with exec review fails, not only a second direct start. It passes on main as it stands (no Go runs codex yet) and once codex-review-go lands. `go test -v ./internal/layers/` prints what it covers, as the other checks do.

**Done when:**
- (1) go test ./internal/layers/ passes. (2) Fixtures under internal/layers/testdata/codexreview/ make the check fail on a second file that starts codex with exec review, on a command outside internal/codexreview that calls Codex.Start with exec review, and on a second file that builds the herdr Codex adapter; each failure names the file and line. (3) On a worktree copy without .git, a fixture case goes red with the adapter-call rule removed; the PR quotes the FAIL line. (4) go vet ./... and go test ./... pass.
