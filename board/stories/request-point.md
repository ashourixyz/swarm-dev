---
kind: code
status: blocked
epic: work-requests
depends_on: [request-record]
needs: "request-record (cmd/swarm/request.go's map of verbs and its lead check)"
touches: ["cmd/swarm/request_point.go", "cmd/swarm/request_point_test.go", "commands/swarm.md:pointing a request", "docs/reference-lead.md:swarm.sh request point", "cmd/swarm/usage.txt:swarm.sh request point", "internal/adapter/sqlite/requests_point.go", "internal/adapter/sqlite/requests_point_test.go", "commands/swarm.md:recording a request"]
estimate_lines: 290
---

# The lead points a request at its story, epic or PR, drops it or forgets it

Needs from request-record: the map of verbs in cmd/swarm/request.go, whose entry has checked for the lead already. RequestEnd and the helper every change goes through come from request-table. A new internal/adapter/sqlite/requests_point.go adds RequestPoint and RequestForget through that helper.
Three verbs in a new cmd/swarm/request_point.go: `point <id> story|epic <slug>` or `point <id> pr <URL>`, `drop <id>`, and `forget <id>`. An id is matched whole. Each says in one line what it did, by the id and never by the words.
The kind is named so that a mistyped slug is not taken for the other kind. A slug that both a story and an epic have on the board is refused, since events.tsv does not say which of the two finished.
point checks before it writes, so a typo is refused. A story or epic must have its file on the board and not be done. A PR's URL must have the form reconcile.PRKey takes. It makes no GitHub read: reconcile reads the PR's state later, and leaves the request open while it cannot. Pointing at a merged PR is fine: that is how the lead closes a request whose story has already left the board.
Only the kind, the name and the time are stored, never a status. An open request can be pointed again.
drop ends any open request, a standing one too. forget removes the row of any request, through the store's own delete. Its docs say that a store moved aside after damage keeps the line until tidy removes that file.
commands/swarm.md tells the lead to record each thing the user asks for that it will not finish in that turn, with --standing for work that stays on its loop, to tell the user the id, and to point the request as soon as a story, epic or PR exists for it.

**Done when:**

1. point stores the kind and the name for a story, an epic and a PR, and the store holds no status.
2. A slug with no file, a story's slug given as an epic, a slug that a story and an epic share, a done story and a URL of another form are each refused with the reason, and the store's bytes stay as they were. Skip the check and it goes red. No verb calls gh.
3. drop ends an open request and a standing one with the date. Dropping one that has ended, and any verb on an id that is not there, exits 1 and names the id.
4. forget says that it removed the request. Its words are then in no file of the store while a second process has it open, and in no line of events.tsv. A request that another process changed after the read is neither pointed, dropped nor forgotten, and the command exits 1.
5. With SWARM_AGENT set each of the three exits 1 and changes nothing.
