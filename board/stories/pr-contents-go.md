---
kind: code
status: blocked
epic: port-board-readers
risk: high
port: true
depends_on: [board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines]
needs: board-store and the helper epics (helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines): this epic is planned ahead of them, so every story waits until they land
touches: [internal/merge/contents.go, internal/merge/contents_test.go, internal/merge/testdata/contents/]
estimate_lines: 190
easy: false
---

# Go reads a file at a ref on GitHub byte for byte, with pr_contents's exit codes

risk high: merge_read, release_check and pr_hld read through it. A function with no caller yet. Add internal/merge/contents.go: Contents(ctx, host, repo, path, ref) through iface.CodeHost.Run's raw stdout. Do not use hostCalls.gh: it rejects non-UTF-8 and turns CRLF and lone CR into LF (internal/merge/gh.go:97,112), while pr_contents prints gh's bytes through cat (bin/lib/merge.sh:306). Reuse only gh.go's error and deadline handling where it leaves the bytes alone. It sends `gh api repos/<r>/contents/<path>?ref=<ref>` with Accept raw, the path and ref escaped as Python's urllib quote did. It returns absent on HTTP 404 and a failure on anything else, with the caller's deadline, keeping the bounded-read contract. Go tests carry every contract tests/pr_contents_test.sh checks directly today (raw bytes, absent vs failure, stderr text, escaped path, escaped arbitrary ref), with testdata recorded from the bash, so they outlive it. It is the one copy merge's callers use later. Unexported package-level names start with contents: other stories add files to internal/merge at the same time.

**Done when:**
- `go test ./internal/merge/` passes, with byte-for-byte cases for a file with CRLF, a lone CR, invalid UTF-8, no trailing newline and two trailing newlines; a 404 (absent), a 500 (failure); a path with spaces and `#`; an arbitrary ref with `/` and `#`. The PR body lists each direct check of tests/pr_contents_test.sh with the Go case that carries it. It shows FAILs from a worktree copy where a 404 is reported as a failure, and where CRLF becomes LF.
