---
kind: code
status: blocked
fix: true
depends_on: [waits-projects]
needs: waits-projects (its edit of claim, which this one changes next)
touches: ["internal/leadfile/leadfile.go:Replay and Claim", "internal/leadfile/leadfile_test.go:the resumed lead", cmd/swarm/lead_cmd.go:claim, "cmd/swarm/lead_cmd_test.go:the resumed lead", "docs/reference-lead.md:The lead file", "internal/tidy/oldlead.go:shared's comment", "internal/tidy/oldlead_test.go:the resumed lead"]
estimate_lines: 130
easy: false
---

# A resumed lead's row in the lead file names its live process

Needs nothing another story adds. waits-projects edits claim in cmd/swarm/lead_cmd.go too, so this one builds after it.

- Today `claude --resume` keeps the session id in a new process, and a claim by that id writes nothing (cmd/swarm/lead_cmd.go:187). So .swarm/lead/leads.tsv names a dead pid for as long as that session leads, and outside-check would call a working lead gone.
- In claim's Already arm, when CLAUDE_PID is not the row's pid, read ps once. When the row's process no longer runs and ps gives this pid a start, append one claim row: the same id, this pid, its start. Otherwise write nothing, as now. So a tick at the same pid reads no ps, and two live sessions with one id do not take turns adding rows.
- Replay (internal/leadfile/leadfile.go:251): a row by the session that leads sets LeadRow's Pid and Start and nothing else. Its At, what TookFrom gives and the superseded marks stay. The file's format does not change, and an older version skips such a row.
- The printed line, the exit and events.tsv stay as they are, since the lead has not moved.
- tidy, cmd/swarm/lead_stop.go:251, next_lead.go:44 and next_took_over.go:115 read LeadRow too: check that each is right with the live pid. In tidy a live row ends its `the lead is gone, stop nothing` case, so it can now stop a superseded session it kept before, and never the session that leads. Correct the comment at internal/tidy/oldlead.go:265, which says a resumed lead keeps its old row, and leave its rule as it is.
- Docs: The lead file in docs/reference-lead.md.

**Done when:**

- A test: sess-a leads at pid 101, then claims at pid 202 with 101 gone from ps. Replay gives 202 and its start, stdout is the same line, and events.tsv has no new line. Drop the append, or let Replay skip the row, and it goes red.
- A test: with 101 still running, with a ps that fails, and with no start for 202, the file is unchanged. Drop any of the three checks and it goes red.
- A test: a second claim at pid 202 reads no ps and adds no row.
- A test: a lead that took over from another session and was then resumed still gives that session and the time of the take-over from TookFrom. Put the whole new row in LeadRow and it goes red.
- A test: after the resume, a claim with a new id at pid 202 prints the rekeyed line, not the took-from line. It is red on today's code.
- A tidy test: after the resume, --stop-old-lead names the superseded session's process alone. With the resumed lead's own pid in that list it goes red.
