---
kind: code
status: ready
epic: shared-pr-read
fix: true
depends_on: []
touches: [internal/merge/pollcache_share.go, internal/merge/pollcache_share_test.go]
estimate_lines: 140
easy: false
---

# merge.Share: a read through the poll cache that a caller in another package can use

This story needs nothing from another story.

Add internal/merge/pollcache_share.go with an exported `Share{Store iface.Store; Dir string; Age int; Pid int; Pause func(time.Duration); Now func() time.Time}` (a nil Now is clock.Real) and one method.
`Read(ctx, argv []string, fetch func() (string, error)) (string, error)` is pollThrough (internal/merge/pollcache_lock.go:81-132) over `pollRead{argv, "", fetch}`, with an accept that takes every reply, under the caller's ctx. So a bound the caller sets also ends a wait on another reader's lock.
A Dir of "" or an Age of 0 is off: Read calls fetch and writes nothing.
The form, key, entry file, lock and prune stay as pollcache.go and pollcache_lock.go have them, so an entry that the command form (PollCache) wrote for an argv is the one Read takes for that argv.
pollCache takes its now from Share.Now. Share builds pollCache with no age file, so it notes no took line; say so in a comment.
Nothing calls it yet.

This is the epic's one story that changes internal/merge, a protected package, under the user's go of 2026-12-13 (the v0.48 HLD's § User decisions). It imports nothing new.

**Done when:**
- internal/merge/pollcache_share_test.go: two Reads of one argv in one Dir within Age call fetch once; with Now pinned Age seconds after the first, a third Read calls fetch again.
- A Read whose fetch returns an error keeps nothing: the next Read of that argv calls fetch again.
- A Read whose ctx ends while a live pid holds the form's lock returns an error that wraps ctx's cause within one pollLockPause, and never calls fetch.
- A Read takes an entry that PollCache's command form wrote for the same argv.
- A Dir of "" or an Age of 0: Read calls fetch every time and writes nothing.
- go test ./internal/merge/ ./internal/layers/ pass, and each new case fails with the rule it checks broken, in a worktree copy without .git; the PR quotes the FAIL lines.
