---
kind: code
status: blocked
epic: helpers-panes
costs: none
port: true
depends_on: [ci-gate-go-cache-store, ci-gate-go-records, helpers-shared-base, helpers-shared-report]
needs: Nothing open from helpers-shared: go-store-files has merged (f2b2a06f, https://github.com/redscaresu/swarm-dev/pull/1209). ci-gate-go-cache-store (https://github.com/redscaresu/swarm-dev/pull/1231) and ci-gate-go-records (https://github.com/redscaresu/swarm-dev/pull/1240): no package of theirs, only the clash on internal/iface/iface.go:Store.; helpers-shared-base (the store file methods, go-store-files) and helpers-shared-report (report.session_log in Go, go-report-logs): this epic is planned ahead of them, so every story waits until both land
touches: [internal/iface/iface.go:Store, internal/adapter/store/store.go:ReadTail, internal/adapter/store/store.go:ReadFrom, internal/adapter/store/store.go:WalkFiles, internal/adapter/store/store_test.go:session reads, internal/frontmatter/frontmatter_test.go:failing]
estimate_lines: 170
easy: false
---

# The store reads a file's tail, a file past an offset, and a folder's files by suffix

Builds on iface.Store as go-store-files left it (f2b2a06f, https://github.com/redscaresu/swarm-dev/pull/1209, merged). Add to iface.Store and internal/adapter/store three reads. ReadTail(path string, n int64) (tail []byte, size int64, err error): the last n bytes and the file's size, as last_work and log_turn_over read from the end (session_mtime.py:18-37, log_turn_over.py:7-14). session-tail-go's reader interface names this exact signature. ReadFrom(path string, offset int64) ([]byte, error): the bytes past offset, as session_took reads past its mark. WalkFiles(dir, suffix string): every file under dir whose name ends in suffix, with its mtime, dir taken literally, as usage_estimate.py's recursive glob of **/*.jsonl reads (:74-77). Update every Store test double. internal/frontmatter/frontmatter_test.go's failing (:268-284) gains the three, each failing as its others do. cmd/swarm/frame_test.go's recordingStore and internal/events/events_test.go's failingStore embed store.Files, so they take the real reads, as they are meant to. Any double a PR merged since adds gets the same treatment, and the PR names each. Nothing calls the reads yet. Edits no line of iface.go outside Store. ci-gate-go-cache-store and ci-gate-go-records also touch iface.go:Store, in other epics, hence the depends_on.

**Done when:**
- (1) Store tests: ReadTail of a file shorter than n gives all of it and its size; ReadTail of a missing file fails wrapping fs.ErrNotExist; ReadFrom past the end gives nothing; WalkFiles finds a.jsonl two folders down under a folder named with [ and *, and skips a.jsonl.tmp. (2) Each test goes red with its read's rule broken, shown on a worktree copy without.git. (3) go vet./... and go test./... pass, with frontmatter's failing failing on each new read.
