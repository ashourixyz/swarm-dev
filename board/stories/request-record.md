---
kind: code
status: blocked
epic: work-requests
depends_on: [request-table]
needs: "request-table (internal/adapter/sqlite/requests.go's RequestAdd, internal/requests/requests.go's rule for a line)"
touches: ["cmd/swarm/request.go", "cmd/swarm/request_test.go", "cmd/swarm/testdata/work_clock/request", "cmd/swarm/usage.txt:swarm.sh request add", "internal/cmdevent/cmdevent.go:Start", "internal/cmdevent/cmdevent_test.go:request's target", "docs/reference-lead.md:swarm.sh request add", "docs/reference-lead.md:A store that was moved aside", "docs/reference-logs.md:request", "docs/running.md:What you asked for", "AGENTS.md:Commands", "rules.md:the session log rule", "docs/reference-lead.md:the store and an agent"]
estimate_lines: 320
risk: high
---

# swarm.sh request add records what the user asked for, from the lead's session alone

Needs from request-table: RequestAdd in internal/adapter/sqlite/requests.go, and the rule for a line in internal/requests/requests.go.
This is the story that makes the first write possible. From its release on, a project whose lead records a request gets .swarm/store.db. Its tests for a full disk, a locked store, a damaged one and a newer version's are in this same PR. No other story can write first: each only changes a request that is already there.
The form is `swarm.sh request add [--standing] <file>`. It reads one line from the file, stores it with owner lead and the time, and prints `request 3: recorded`. --standing marks work with no end.
Only a regular file is taken. /dev/stdin, a pipe and a folder are refused before any read, since a pipe's text is gone once read and one with no writer hangs.
The words are never an argument, so they reach neither the process list nor .swarm/events.tsv. A heredoc puts them in the shell's own argument, so the docs tell the lead to write them to .swarm/request.txt with the Write tool, and to delete it once the command says it is recorded. git ignores that path and handover does not copy it.
The entry checks the session before it looks up a verb, so no later verb can skip it. SWARM_AGENT or SWARM_GH_CALLER set is refused. Then hookLead.leads (cmd/swarm/hook_lead.go:43) must say that the lead file names CLAUDE_CODE_SESSION_ID, or the lead's own process after a /clear.
The refusal never sends a session to `swarm.sh lead` while another one leads, as that command would take the lead from it. A superseded session gets leadfile.SupersededLine. With another lead recorded, it says that another session leads and that only it records. Only with no lead recorded does it name `swarm.sh lead`.
The check is a function of its own, which request-ends calls.
This is a check in the command and no wall: a process with the user's own rights can open the file, and a subagent of the lead runs in the lead's own session, so it passes. The docs say so in two sentences.
Verbs are a map that each verb's file adds itself to from an init, so request-point adds its three in a file of its own.
Every failure exits 1 with the adapter's words. Once the file has been read, a failure adds that the file still holds the text. main logs a die's first line in events.tsv (internal/cmdevent/cmdevent.go:208), and the lead may type the words where the file or the verb goes, so no error quotes an argument or the line. In internal/cmdevent the target of request is always `-`, as tidy's is.
The command takes its sqlite.Record as a parameter, as doctorCmd takes its deps, so a test can shorten Wait. For the full disk no seam is added: the test file calls the driver's RegisterConnectionHook from an init, and the hook runs `PRAGMA max_page_count = 1` only for a store under that test's folder, and only once the test has turned it on, after the first requests are stored. That limit stops only a write that needs a new page, so the test fills the page with lines near the cap until SQLite refuses one.
rules.md's rule against reading a session log names .swarm/store.db, its journal, a copy that was moved aside and .swarm/request.txt too. It keeps the words `any session log`, once (internal/brief/story_rules_test.go:77).
request-point tells the lead to use the command, in commands/swarm.md, since a request that cannot be dropped yet should not be recorded.
docs/running.md gains `What you asked for`. It says that a write moves a damaged store aside and leaves the lead a note, and that an older version refuses a newer version's store and names the one to install.
It also says how to get open requests back after a repair: `sqlite3 <the file the note names> "SELECT id, line FROM requests WHERE ended IS NULL"`, then record each one again. Ids start at 1 again in the new store. tidy removes the old file after 30 days.
The line `No command writes to the store yet, so none leaves this note` leaves docs/reference-lead.md:1242.
This is the one story that changes AGENTS.md. It adds a line for `swarm.sh request` that names no verb, and says what request-list, request-next and request-expiry add to `work`, `next` and `tidy`, which ship in the same release.

**Done when:**

1. From the lead's session, add exits 0, prints the id, and the store holds the line, owner lead, the time and the standing mark. It does the same after a /clear: a new session id with the lead's CLAUDE_PID and start.
2. With SWARM_AGENT set, with SWARM_GH_CALLER set, from a session the lead file does not name, and with no session id, it exits 1 and makes no store. Take out either check and its case goes red. A second session is refused while the first leads: the message does not name `swarm.sh lead`, and leads.tsv is unchanged.
3. SQLite itself reports the disk full: the command exits 1 with the adapter's full-disk words and says that nothing was stored, the lead's file still holds the text, and the requests stored before are all there. The test asserts those words, and not only that the hook ran.
4. With the store's lock held by another process it exits 1 and says so. Beside a store of a newer release it exits 1, names the release to install and changes no byte.
5. Beside a damaged store it exits 0, the request is in the fresh store, stderr names the moved file, and the lead's note is in .swarm/inbox.
6. Each name in AGENT_ENV, one name under each prefix, and the Foundry and Bedrock credentials hold a marker, added to PATH, HOME and TMPDIR and in place of the rest. After an add that worked and one that failed, the marker is in no file under .swarm/ and in no output. Store or print the environment and it goes red.
7. A marker in the line is in no line of events.tsv after an add that worked, one that failed, and two calls with the words typed in place of the file and of the verb. Make the target the first argument and it goes red.
8. A file with two lines and a blank one are refused, and nothing is stored. So are /dev/stdin, a pipe with no writer, which does not hang, and a missing file: none of the three says that the file still holds the text.
9. After a failed add, a marker in .swarm/request.txt is in no file of a handover.
10. TestMovedWorkClock passes with a row for request, and the docs tests pass.
