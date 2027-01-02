---
kind: code
status: blocked
epic: work-requests
depends_on: [request-table]
needs: "request-table (internal/adapter/sqlite/requests.go's Requests)"
touches: ["cmd/swarm/next.go:nextCmd", "cmd/swarm/next_requests.go", "cmd/swarm/next_requests_test.go", "internal/requests/next.go", "internal/requests/next_test.go", "commands/swarm.md:the open request lines", "docs/reference-lead.md:next prints its front lines first", "cmd/swarm/usage.txt:swarm.sh next"]
estimate_lines: 210
---

# swarm.sh next names each open request first, in any lead's session

Needs from request-table: Requests in internal/adapter/sqlite/requests.go.
nextCmd prints one line for each open request after its superseded check and before the front lines: its id, how long it has been open, whether it is standing, and that `swarm.sh work` prints its words. It never prints the words. Ages use next.WaitAgeWords.
The read and the print go in a new cmd/swarm/next_requests.go, as next_took_over.go does for its line, and the words in a new internal/requests/next.go. nextCmd alone prints them, so _step, the Stop hook and the drive never see one.
When the store cannot be read, or a newer version wrote it, one line says so and why. next's exit stays as it was. With no open request it prints no line.
It writes nothing and asks GitHub nothing. A request whose work has ended is named until reconcile records the end, and the loop runs reconcile before next.
commands/swarm.md says what the lead does with the line: it is the owner, so it carries on with that request or tells the user where it stands. The docs of this story must not name `swarm.sh request`: docs_text_test.go fails on it until request-record has merged.

**Done when:**

1. A request is recorded, a second session takes the lead with swarm.sh lead, and its next prints that request's id and age above every other line. The first session's next prints only its superseded line. The takeover changed no byte of the store. Print the line after the front lines and it goes red.
2. A standing request is named as standing. A done one and a dropped one are not named.
3. A marker in the request's line is nowhere in next's output, with a healthy store and with a damaged one whose schema row holds it.
4. Beside a damaged store and beside a newer version's, next says that the requests could not be read, and exits as it does with no store. While another process holds a write open, its exit is the same too. TestMovedStoreReadsChangeNothing passes. Drop the line and it goes red.
