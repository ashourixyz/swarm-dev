---
kind: code
status: ready
epic: waits-notified
depends_on: []
touches: [internal/notify/item.go, internal/notify/record.go, internal/notify/send.go, internal/notify/notify_test.go, "internal/handover/copy.go:Left out, notified.tsv", internal/handover/copy_test.go:notified.tsv, docs/port/locks.tsv, docs/reference-logs.md:notified.tsv]
estimate_lines: 300
easy: false
---

# One function decides which waiting items to notify, sends one notification and records it

Needs nothing: the post, the interval and the quiet hours come in as plain values, so it builds beside the other two. Nothing calls it yet.

- New rules package internal/notify. Item has Kind (next's WaitKind, or question, login or board PR), Slug, Link, Since, Decision, HoldsUp, Head and Unchecked. Its key is kind, slug, link, for a PR the head its review or its hold names in the board's own records (empty when none does), and for a question when it began. So a PR held again at a new head is a new wait, also when no look saw it gone. Never a row's text, which changes each minute.
- Urgent, from one table: a question and a login (they stop a build); merge, stage PR, plan PR, finish PR and board PR (they stop a merge); any other Decision that holds something up (it stops a start). A blocked story, a staged epic, a `merge unread` row and a draft epic the lead sets active are never sent, since the user has nothing to do. The rest are grouped.
- Send(Deps, items, the kinds the caller could read) is the one function the watcher calls now and outside-check later. With quiet hours on, or on a machine that shows none, it does nothing and writes nothing. Otherwise it picks the items with no record: the urgent ones, and the rest too once the interval has passed since the last group or quiet hours have ended since it. Then it makes at most one post.
- Before the post it hands the picked items to the caller's Check, which may mark one Unchecked or hold it back. An item held back is not asked about again for 5 minutes.
- The text names this project's folder. One item gives its kind, slug and link. Several give the count by kind, each question's agent and pane (the list hides a question at first), how many PRs were not checked, and `swarm.sh waits`. Control characters are dropped.
- The record is .swarm/notified.tsv: a row for each item sent, with the time, and rows for the last group, a failed post, an item held back, and doctor's test and yes. Every write of it, `Send`'s and the exported one of a named row, goes through one helper that takes the lock, reads the file again, changes its own rows and replaces the file whole. Rows it does not know stay as they are. It holds keys and times alone, never a row's text. Export the read and the write of one named row, for notify-doctor.
- An item that leaves the list loses its row, so one that comes back is a new wait. The caller says when it read the items, and a row written after that is never dropped. Only a kind the caller could read loses rows, and a merge item that could not be read keeps its PRs' rows.
- Two senders: once Check has run, take .swarm/notified.lock with dirlock.Take (one try, stale after a minute), read the clock and the file again, and decide afresh: quiet hours, the interval since the last group, the wait after a failed post, and what the other sent. Then post and record. A held lock sends nothing, and the next poll tries again. Check runs before the lock, so the lock is held for one post.
- When the file cannot be read or written, post nothing and return why. A failed post records no item, and no post is tried for 5 minutes.
- handover already leaves an unlisted file behind. Add the file to copy.go's Left out comment, and no Keep entry. Add the lock's row to docs/port/locks.tsv and the file to docs/reference-logs.md.
- A sender killed between its post and its record posts that one notification again. The desktop and the file cannot be changed as one step, and the other order could lose a wait. The epic says so.

**Done when:**

- A table test gives each of next's 14 kinds and the three others its class or `never`, with and without something held up. Move one kind and it goes red.
- A test: five new urgent items and three others give one post that names 8. The next run posts nothing. Post for each item, or record none, and it goes red.
- A test with a fixed clock: a grouped item 29 minutes after the last group is not sent and at 30 it is; an urgent one at 1 minute is sent alone and does not restart the interval. Let it restart and it goes red.
- A test: an urgent and a grouped item found in quiet hours post nothing and write nothing, and the first run after gives one post that names both, inside the interval too. Record them in quiet hours and it goes red.
- A test: an item gone from a good read and back is sent again; one missing because its kind could not be read is not. Drop rows on a failed read and it goes red.
- A test with two Sends at once on one file: one post for the same items. With a different grouped item each, one post within the interval. When the first one's post fails, the second posts nothing. Decide before the lock alone and it goes red. A lock folder over a minute old does not stop a send.
- A test: a post that fails leaves no item row, is not tried at 4 minutes and is at 5. Record the item and it goes red.
- A test: with a file that cannot be written there is no post. Post first and it goes red.
- A CopyTree test leaves notified.tsv behind, and TestKeepIsHandoverPys passes unedited.
- A test: a Check that runs past the start of quiet hours gives no post and no item row, and one post comes after they end.
- A test: a Send whose items were read before another's record leaves that record, and the next run does not post the item again. Prune by the old list and it goes red.
- A test: a notified PR whose head moves and is held again is sent again, with no look in between that missed it, and one at the same head is not. Leave the head out of the key and it goes red.
- A test: a write of a named row beside a Send, in each order, keeps both. Skip the lock in it and it goes red.
- A test: a run ended after its post and before its record posts that item once more and no other.
