---
status: active
parent: sqlite-store
depends_on: [work-list]
---

# Work that has gone quiet is raised with nobody asking

The raise in goal 2 of `sqlite-store`, for work on the board. It uses the owner and the last movement from `work-list`.

**Done when:**

1. Work that waits on an agent or on the lead is raised once it has not moved for a set time: one setting, 30 minutes by default.
   Work that waits on CI, the merge queue, the machine's load, a dependency or a clash takes that thing's own limit where the swarm has one, and is not raised where it has none. Work that waits on the user is on the `waits` list already.
2. Time the machine slept does not count, and a test shows it.
3. Before the raise ships, the rule is run over this board's `events.tsv`, and the PR quotes the result. The goal fails if it would have raised more than 3 pieces of work a day that went on to merge.
4. The lead gets a `wait --lead` line. The user gets it on the list and as a notification, through the watcher and the outside check, so it arrives when the lead is the one that is stuck. The outside check still starts nothing.
5. Each quiet spell is raised once. The line names the work by its id and age, says what it waits on and holds no request's words.
6. Two tests replay the log's cases in general words: a ready story that waits on nothing but a builder is raised to the user by minute 30, and work that has not moved for hours is raised though its owner's messages say it is moving.
7. An open request that points to a story, an epic or a PR, and is not a standing one, is raised by this rule, by its id and age only. Its story waits for `work-requests`, and no other does.

Out of scope: prompts with no answer, which `prompt-rows` raises by this rule.

**Constraints:** the parent's Constraints and Non-goals hold here.

**Areas:** internal/work/quiet.go, cmd/swarm/lead_queue.go:the quiet line, internal/leadagents/queue.go:the quiet line, cmd/swarm/waits.go:quiet work, internal/next/waititem.go:the quiet kind, cmd/swarm/outside_check.go:quiet work, internal/notify/item.go:quiet work, bin/settings:the quiet setting, docs/reference-lead.md:quiet work, docs/running.md:what notifies you

**Your part:** none.
