---
kind: lead
status: blocked
epic: prompt-hook-day
depends_on: [prompt-hook-log]
needs: prompt-hook-log (the log, in a release)
touches: ["docs/reference-lead.md:what reaches the lead's hooks", "board/epics/prompt-rows.md"]
estimate_lines: 60
---

# One day shows which prompts are the user's own

Needs the log from `prompt-hook-log`, in a release that is installed on this Mac.

1. Cut the patch or minor that holds the log, and install it.
2. **You:** start the lead's session again (`/exit`, then `claude --continue`), so that it loads the new hooks.
3. The lead writes `.swarm/lead/prompt-log` and leaves it for a day of normal work. It keeps its own list of when each of these happened: a typed prompt, a loop tick, a `wait --lead` exit, a subagent's report and a slash command.
   The list holds kinds and times, never what was typed.
4. The lead compares the list with the log, then deletes the file.
5. The lead writes what fired for each of the five, with the counts, into `docs/reference-lead.md`, and names the rule that tells typing from the rest, or says there is none.
   It also says whether the Stop hook logged verdicts that day.
6. The lead puts the rule into the `prompt-rows` epic. With no rule, it rewrites that epic as `prompt-hook-day` says, and tells the user that the row for each prompt is dropped.
7. If `prompt-rows` will not use the log's code, the lead files a story that deletes it.

**Done when:** the dated note is in `docs/reference-lead.md` with a count for each of the five, `prompt-rows` names the rule or is rewritten, and `.swarm/lead/prompt-log` is gone.
