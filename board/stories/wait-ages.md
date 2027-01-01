---
kind: code
status: ready
epic: waits-list
depends_on: []
touches: [internal/next/waitage.go, internal/next/waitage_test.go]
estimate_lines: 280
easy: false
---

# How long each item has waited, from the records the swarm already keeps

New internal/next/waitage.go: WaitAges answers since when a PR (by URL) or a board item (by file) has waited, or that it is not known. It takes plain values, so it does not wait for wait-items. It writes nothing and keeps no first-seen file.

- A PR: date the wait it is in now. A hold counts only while internal/next's ProtectedHolds still counts it, so not one whose PR has moved to a newer head. Else take the newest of its ok `review` line and its `kept` line in .swarm/events.tsv. A `merge` line that ends `held:` dates a PR that has neither. Match the whole URL, never a prefix.
- A board item: the newest commit that changed its `status:` line. Read the whole board with one bounded git process, `git log --name-only -G'^status:'` over stories, epics and hld: it took 0.45 s on this board. Do not start one git per item.
- A story a later `unblock` line in events.tsv made ready counts from that line, since board state holds no time.
- Not known: a board outside git, a file with no commit, a time in the future, or a git that failed or was cut. A failed read also returns its error, for stderr.
- One function gives the words: `12 min`, `3 h`, `2 d`, or `age not known`. Never 0 or an empty value for a time nobody recorded.
- A rules package: git comes in as iface.Repo, files as iface.Store, now as an argument.
- A row that has only a branch (plan, finish, stage, board and release PRs): the commit time of its origin ref, from one `git for-each-ref` for all of them.
- Say `age not known` and not an older commit's time when the file's status now differs from the last commit's (an uncommitted edit, or a board state with no log line that dates it), and when its `kind:` changed after its status did, since that change can be what made it the user's.

**Done when:**

- A table test: a held PR; a hold that a newer head has passed, followed by a review (the review's time); reviewed then kept, and kept then reviewed (the newer each time); and a PR with no record (`age not known`). Always prefer the hold, or the review, and it goes red.
- A test with PRs 33 and 333 in the log gives each its own time. Match by prefix and it goes red.
- A test on a real temp git repo: a status change gives that commit's time and a later edit of the body does not move it. Drop -G and it goes red.
- A test counts git runs over a board of 20 items: one. Read per item and it goes red.
- A test: a git that fails or times out gives `age not known` and an error, and an item with an `unblock` line after its commit counts from that line.
- A test: an uncommitted status edit, a board state with no log line behind it, and a kind changed after the status each give `age not known`. Fall back to the last status commit and it goes red.
- A test on a temp repo with three branches gives each its commit time from one git run.
