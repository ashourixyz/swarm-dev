---
status: active
parent: sqlite-store
depends_on: []
---

# What the user asked for is kept until it is finished

The requests in goal 2 of `sqlite-store`, and what its goal 5 says of them. It is the first thing the store holds.

**Done when:**

1. The lead records a request as one line it writes, with an owner. Only the lead's own session records, closes or drops one, and a test has an agent refused.
   A request points to its story, epic or PR once there is one, and never holds that item's status.
2. A request stays open until it is marked done or dropped. It is done once the story or PR it points to has merged or finished. The merge or finish writes nothing to the store: the lead's next run sees that the item has ended and records the date. No command but the lead's own recording fails because the store is locked or full.
   One with nothing to point to is closed by the rule `prompt-rows` adds. Until then it stays open, is listed and is not raised, and a test refuses to close it.
3. A standing request, such as work to keep on the lead's loop, is marked so when it is recorded. It is listed and never raised.
4. A request outlives the lead. After a restart, a `/clear` or a new lead, `swarm.sh next` names each open request the lead owns, by its id and age, before any other step, and the new lead is its owner. A test records a request, has another session take the lead, and finds it there.
5. `swarm.sh work` lists the open requests with the board's work, and prints who had a request and when over the last 30 days. An agent's `swarm.sh work` prints no request line, and the rule in `rules.md` against reading a session log gains the store's file.
6. Moved to `quiet-work`, whose item 7 raises a request by the rule it builds. This epic raises nothing, so it does not wait for that one.
7. A request that is done or dropped is kept for 30 days. `swarm.sh tidy --yes` then removes it and says how many it removed. An open one is never removed for its age.
8. `swarm.sh request forget <id>` removes a request's line and says so. This and `tidy` both delete through the store's own rule, which `store-driver` tests.
9. No column holds a credential and no command stores its environment. A test records a request with every credential variable an agent may get set to a marker, and finds no marker in the file.
10. The requests can be printed with no SQL. Where the store cannot be read, `work` and `next` say so and never print 0. The rollback steps in `docs/running.md` gain one line: print the open requests first.
11. This is the first command that writes to the store, so it proves and documents what `store-holds-up` built for it. SQLite reports a full disk while the lead records a request: the command exits non-zero, says that nothing was stored, and the lead's text is not lost.
    The docs say that a write moves a damaged store aside and leaves the lead a note, and that an older version refuses a newer version's store and names the one to install.

Out of scope: a row for each prompt, and messages between agents.

**Constraints:** the parent's Constraints and Non-goals hold here.

**Areas:** internal/requests/requests.go, internal/adapter/sqlite/requests.go, cmd/swarm/request.go, cmd/swarm/work.go:the requests, cmd/swarm/next.go:open requests, cmd/swarm/tidy.go:old requests, cmd/swarm/reconcile.go:ended requests, commands/swarm.md:recording a request, rules.md:the session log rule, docs/running.md:what you asked for, docs/running.md:going back a version, docs/reference-lead.md:recording a request

**Your part:** none.
