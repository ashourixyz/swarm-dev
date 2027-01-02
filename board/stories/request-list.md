---
kind: code
status: blocked
epic: work-requests
depends_on: [request-table]
needs: "request-table (internal/adapter/sqlite/requests.go's Requests)"
touches: ["cmd/swarm/work.go:workCmd", "cmd/swarm/work_requests.go", "cmd/swarm/work_requests_test.go", "cmd/swarm/work_test.go:the lines for no request", "internal/requests/list.go", "internal/requests/list_test.go", "internal/leadfile/leadfile.go:Led", "internal/leadfile/leadfile_test.go:TestLed", "docs/reference-lead.md:swarm.sh work", "docs/running.md:Where everything stands", "docs/running.md:Rolling back a prerelease", "cmd/swarm/usage.txt:swarm.sh work", "docs/running.md:Watching a run"]
estimate_lines: 290
---

# swarm.sh work lists what the user asked for, with who had it and when

Needs from request-table: Requests in internal/adapter/sqlite/requests.go.
swarm.sh work prints a part for the requests above the board's rows. An open one gives its id, owner, standing mark, what it points to, when it was recorded and its line. One that points to a story or epic also gives that item's last movement, from the rows the same run has made. Any other says it was last touched when it was recorded. The longest quiet comes first.
Ended requests follow, with done or dropped and the date. Every request in the store is printed, so its content can be read with no SQL. tidy removes the ended ones after 30 days.
A request's owner is always the lead, so who had it is who led. One list under the requests gives each session that led and from when to when, over the last 30 days. It comes from a new function Led in internal/leadfile over the rows of leads.tsv.
Nothing trims leads.tsv, and handover does not copy it, so a machine that takes a handover starts a new one. The list always gives the date of the file's first row, and says that who led before it is not known. A lead file that cannot be read gives `not known` and why.
With SWARM_AGENT or SWARM_GH_CALLER set, work prints none of this, not even that the store cannot be read.
With no store or no request it says that no request is recorded. A store that cannot be read, or that a newer version wrote, gets a line that says so and why. The exit stays as it was. work still takes no argument and writes nothing.
docs/running.md's rollback steps gain one line: run swarm.sh work first and keep what it prints, as an older version does not read the store. The docs of this story must not name `swarm.sh request`: docs_text_test.go fails on it until request-record has merged.

**Done when:**

1. With a request that points to a story, a standing one, one that points to nothing, a done one and a dropped one, work prints each with its line, and the first with the story's own last movement. Leave one out and it goes red.
2. Session A led when a request was recorded, and B took the lead later. The output names A with both its times and B since its own. A row older than 30 days gives its session from 30 days ago. Read only the last lead and it goes red.
3. The output gives the date from which who led is known. With a lead file that cannot be read it says `not known` and why.
4. With SWARM_AGENT set, and again with SWARM_GH_CALLER set, a marker in a request's line is nowhere in the output, and the output is the same as with no store. Take out the check and it goes red.
5. Beside no store it says that no request is recorded. Beside a damaged store and a newer version's it says that the requests cannot be read, never that there are none. The exit is the same in all three.
6. TestWorkReadOnly and TestMovedStoreReadsChangeNothing pass, and `work --all` still exits 2 with the usage.
