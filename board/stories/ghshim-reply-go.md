---
kind: code
status: blocked
epic: port-hooks
port: true
depends_on: [gh-rate-go, readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers]
needs: gh-rate-go: internal/ghrate, its rate_lines reader and its temp-file rename, which the REST writer reuses.; the epics this one waits on (readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers): this epic is planned ahead of them, so every story waits until they land
touches: [internal/ghshim/reply.go, internal/ghshim/reply_test.go, internal/ghshim/testdata/reply/, internal/ghrate/rest.go, internal/ghrate/rest_test.go]
estimate_lines: 280
easy: false
---

# Go reads gh -i's reply for the shim and writes the REST budget line beside its reader, with no caller yet

Needs gh-rate-go (merged): internal/ghrate, its rate_lines reader (File.lines, internal/ghrate/ghrate.go:80-96) and its write (KeepGraphQL, :98-117, through Store.WriteAtomic's temp file renamed over), which the REST line's writer reuses, so the file's format and its write have one copy. Adds files to internal/ghshim (no package comment) and internal/ghrate; no caller: ghshim-switch wires it. (1) Reply(out) reads gh -i's output as bin/gh-shim/gh:222-237 does: the status line's code (HTTP_RE, :51), header lines up to the CR line, the ETag, a Link with rel=next, the X-RateLimit- Remaining, Limit, Reset and Resource headers in any case (:164-175), and the body, with whether a NUL byte ended it short. No status line means no header block (:239-241). (2) Outcome(reply, kept, paged, signal, rc) is :242-251, the signal Through reports (ghshim-run-go): on a 304 with a kept answer and no signal, serve the kept body, exit 0, budget 304; with a signal, print the body and keep nothing, never run again; on a 200 with rc 0 and an ETag of the right form, print the body and keep it; on many pages (paged and a next Link), run again plainly and mark the file; on a NUL, run again plainly and leave the file; else print the body. (3) internal/ghrate's KeepREST (bin/gh-shim/gh:177-196): with SWARM_GH_RATE set and no signal, write `<remaining> <limit> <reset>` as the first line when all three are whole numbers of at most 12 digits and the resource is core or none named. It reads the file with ghrate's own line reader, keeps a `graphql ` line after it, leaves a file already holding that line as it is, and writes through the same Store.WriteAtomic KeepGraphQL uses. Go testdata records the bash's results.

**Done when:**
- (1) go test ./internal/ghshim/ ./internal/ghrate/ pass, each want as the bash gave it: a 200 with an ETag, a weak ETag, a 304, a 403 with rate headers, a Link next with and without --paginate, a body with a NUL, no status line, headers in Go's case form; each of those with a signal; the rate file missing, holding only a graphql line, holding the same REST line, and a reply naming resource search. (2) On a worktree copy without .git, the test goes red with the graphql line dropped, with a 304 served when no answer is kept, with many pages kept, and with a 200 kept after a signal; the PR quotes the FAIL lines. (3) gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass.
