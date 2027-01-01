---
kind: code
status: blocked
epic: outside-check
depends_on: [notify-rules]
needs: notify-rules (Item, its kinds and classes, the text, and the named rows of notified.tsv)
touches: [internal/outsidecheck/lead.go, internal/outsidecheck/lead_test.go, "internal/next/nowait.go:NoWait and noWaitRunning", internal/leadfile/start.go, internal/leadfile/start_test.go, internal/tidy/oldlead.go:oldleadStart, "internal/notify/item.go:the lead kinds", "internal/notify/send.go:the text and the result", internal/notify/lead_test.go]
estimate_lines: 230
easy: false
---

# Tell from outside any session whether a project's lead is alive, gone or quiet

Needs from notify-rules: Item, the table of kinds, Send's text, and the read and write of one named row of .swarm/notified.tsv. Nothing calls this yet.

- New rules package internal/outsidecheck over iface.Store. ps, herdr's agent list and the clock come in as values or functions.
- Gone: the process in leadfile's LeadRow does not run, or ps gives its pid another start. ps prints a start in the caller's locale: `Thu 31 Dec` in a row from a terminal, `Thu Dec 31` from a job with no LANG. Compare them as times, as tidy does: move oldleadStart (internal/tidy/oldlead.go:365) to leadfile, exported, for both. No row or a pid of 0 is not known. A live pid whose start cannot be compared, or a ps that failed, counts as alive.
- Do not take herdr's list as proof of life: it can still list an agent whose session has ended (docs/reference-building.md:934).
- Quiet: alive, no `wait --lead` runs, and 15 minutes with no poll and no event from the lead's pane. This is next.NoWait's rule. Split internal/next/nowait.go into two exported functions NoWait then calls: since when the lead has been quiet, and whether a `wait --lead` runs. next's line stays as it is.
- The lead's pane is the one herdr lists with the lead's session id, asked for only once .swarm/lead/seen is 15 minutes old. When herdr gives none, take the pane of the session's newest `lead` line in events.tsv. With neither, the lead's own events cannot be read, so say nothing. A lead that never ran `wait --lead` has no seen file and is never quiet.
- Two checks in a row: the first run that finds the lead gone writes a named row with its session and pid, and tells the caller to send nothing in that run. The next one that finds the same lead gone gives the item. So the stop and what waits go out as one notification. A run that finds the lead alive clears the row.
- No item when no agent of the project runs and the list holds nothing the user can act on. Agents are those herdr lists in agentnames.OwnPanes' panes, less the lead's own. Their state is running, none or not known: with no herdr server, or no herdr on the machine, none runs, and a list that failed any other way is not known, which counts as running. A board that could not be read counts as something waiting. So only a known none keeps it silent. herdr can list an agent whose session has ended: that costs one notification for that stop, and no more.
- Two kinds in internal/notify, `lead gone` and `lead quiet`, both urgent, keyed by session, pid and since when, so each stop is a wait of its own. Their sentence comes first in the text: `the lead's session has ended: open it again and run /swarm-dev:swarm`, and `the lead has been quiet for <N> min: in its session, run swarm.sh wait --lead`. The text then says how many items wait on the user, those notified before too, since the user may have missed them. Have Send's result say which kinds it posted and how many, if it does not.

**Done when:**

- A table test gives the state for: alive with a watcher, alive and quiet for 14 and for 15 minutes, a dead pid, a live pid at another start, a pid of 0, no lead file and a ps that fails. Only the 15 minute case is quiet, and only the dead pid and the other start are gone. Take a failed ps as gone and it goes red.
- A test: a row that reads `Thu 31 Dec 13:49:49 2026` beside a ps that gives `Thu Dec 31 13:49:49 2026` is alive. Compare the texts and it goes red.
- A test over three runs of a gone lead: the first gives no item and says to hold the list, the second gives one item, and after a run that finds it alive the next gone run is a first one again. Keep the row and it goes red.
- A table test for a gone and for a quiet lead: no agent, or no herdr server, and nothing on the list gives no item, and each of an agent, a herdr list that timed out, a PR that waits, one already notified, and a board that could not be read gives one. A blocked story alone gives none. Drop the condition and it goes red.
- A notify test: a Send that did not read the lead kinds keeps their rows, and one that read them with the lead back drops them. Drop them in both and it goes red.
- A notify test: a quiet lead and 12 PRs make one post, whose text starts with the lead's sentence, names `swarm.sh wait --lead` and says 12. Leave the lead's sentence out of the several-items text and it goes red.
- internal/next/nowait_test.go and tidy's tests pass unedited, but for oldleadStart's new place.
- A test: with no herdr list, a lead whose newest event is 2 minutes old and whose seen file is 20 is not quiet, and with no pane known either there is no item. Judge by seen alone and it goes red.
- A notify test: 12 PRs already notified and a lead then gone give one post that names the lead and says 12. Count the new items alone and it goes red.
