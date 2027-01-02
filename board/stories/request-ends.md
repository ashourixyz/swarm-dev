---
kind: code
status: blocked
epic: work-requests
depends_on: [request-record]
needs: "request-record (the lead check in cmd/swarm/request.go)"
touches: ["cmd/swarm/request_ends.go", "cmd/swarm/request_ends_test.go", "internal/requests/ends.go", "internal/requests/ends_test.go", "cmd/swarm/reconcile.go:reconcileCmd", "docs/reference-lead.md:swarm.sh reconcile"]
estimate_lines: 290
---

# A request is done once its story, epic or PR has merged or finished, and the lead's reconcile writes the date

Needs from request-record: the lead check in cmd/swarm/request.go. Requests and RequestEnd come from request-table.
A new internal/requests/ends.go says whether what a request points to has ended. Only evidence from the second of the request's `pointed` time or later counts, so an old finish of a reused slug ends nothing. events.tsv keeps whole seconds and `pointed` is in milliseconds, so `pointed` is cut to its second first. point takes only a story or epic that is still open, so a finish in that same second came after it.
An event gives a slug and not whether it is a story or an epic, so request-point refuses a slug that both have.
- A PR has ended when its state is MERGED, whenever that was. A closed one has not.
- A story has when its file is off the board or done, and events.tsv has an ok finish line for its slug, or a reconcile line for it whose outcome starts `ok (finished`. A merge line names the PR and no slug.
- An epic has when its file is off the board or done, and no ok drop line names it. Most epics leave with their last story's PR, and no event of their own is written for that (internal/reconcile/board.go:151, gone.go:106).
So a story that swarm.sh drop or a hand edit took off the board leaves its request open, since what the user asked for is not finished. The lead then points it elsewhere or drops it. An epic file that a hand edit removed ends its request, and the line reconcile prints is how the lead sees it.
reconcileCmd, once its own work went well, ends each open request that points to ended work, with the time it saw it, and prints its id. It does so only in the lead's session and only with no --pid: merge and _ready-tell run the same function with --pid (cmd/swarm/merge_after_steps.go:65), and a merge writes nothing to the store. The drive's reconcile runs in the lead's session and counts.
A PR's state comes from reconcile's own PRState, one gh read for each PR no batch has read, and only while an open request points to one. An unread PR leaves its request open.
A store that is locked, full, damaged or newer is a warning on stderr. reconcile's exit and its other work stay as they were.
There is no verb that marks a request done by hand: reconcile does it on each loop tick, and prompt-rows adds the close for a request that points to nothing. RequestEnd for `done` refuses a request with no pointer and a standing one.
reconcile never ends a standing request.

**Done when:**

1. A request points to a story that merged, one to an epic that went with its last story's PR, one to an epic that swarm.sh finish closed and one to a merged PR. The lead's reconcile dates all four and prints their ids. The test makes the events by running the real commands, not by writing them. A second run changes no byte of the store. A finish logged in the same second as the pointing counts too: compare it with the milliseconds and it goes red.
2. A dropped story, a closed PR, a PR gh cannot read, an open story, a standing request on a merged PR and a request that points to nothing all stay open. So does a request on a new story that reuses the slug of one that merged before it was pointed, once the new one is dropped. Take a missing file alone as the end and the first goes red.
3. With --pid, with SWARM_AGENT set, and from a session that does not lead, reconcile changes no byte of the store. Take out the look at --pid and it goes red.
4. With the store's lock held, with the disk full and with a damaged store, reconcile exits as it does with no store and prints one warning. Return the error and it goes red. For the full disk the page is filled first, as request-record's test does, so that the update needs a new one, and the test asserts the full-disk words.
5. The store refuses `done` for a request that points to nothing and for a standing one.
6. In a project that never recorded a request, with no store and with one that has no requests table, reconcile makes no file under .swarm/ for it, changes no byte and prints no line about requests.
7. With no open request that points to a PR, reconcile makes no more gh calls than before.
