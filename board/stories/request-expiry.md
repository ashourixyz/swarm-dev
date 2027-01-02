---
kind: code
status: blocked
epic: work-requests
depends_on: [request-table]
needs: "request-table (internal/adapter/sqlite/requests.go's Requests and the table)"
touches: ["cmd/swarm/tidy.go:runTidy", "cmd/swarm/tidy_requests.go", "cmd/swarm/tidy_requests_test.go", "docs/reference-lead.md:swarm.sh tidy --yes and the requests", "cmd/swarm/usage.txt:tidy --yes and the requests", "internal/adapter/sqlite/requests_expire.go", "internal/adapter/sqlite/requests_expire_test.go"]
estimate_lines: 170
---

# swarm.sh tidy --yes removes a request that ended 30 days ago, and says how many

Needs from request-table: Requests, and the table, in internal/adapter/sqlite/requests.go.
A new internal/adapter/sqlite/requests_expire.go has RequestsExpire, one DELETE inside write of each request whose ended is 30 days old or more. It reads first, and with no store, no table or nothing due it writes nothing.
runTidy calls it after tidyStoreAside, from a new cmd/swarm/tidy_requests.go. It prints how many requests it removed, and nothing when none was due.
A failure is a warning on stderr and leaves tidy's exit as it was, as tidyStoreAside's does (cmd/swarm/tidy_store.go:13).
It makes no store and never removes an open request. An agent may run tidy, and it needs no lead check: removing an ended request after 30 days closes nothing.
The docs of this story must not name `swarm.sh request`: docs_text_test.go fails on it until request-record has merged.

**Done when:**

1. With a done and a dropped request that ended 31 days ago, one that ended 29 days ago and an open one from 90 days ago, tidy --yes says it removed 2, and the other two are still in the store. Plain tidy removes none. Take the age from opened and it goes red.
2. A marker in a removed line is in no file of the store while a second process has it open. Turn secure_delete off and it goes red.
3. With the store's lock held, and with a damaged store, tidy --yes prints one warning and exits as it does with no store. Return the error and it goes red.
4. With no store, and with one that has no requests table, tidy --yes makes none, changes no byte and prints no line about requests.
