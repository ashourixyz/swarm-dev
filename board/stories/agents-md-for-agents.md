---
kind: docs
status: ready
touches: [AGENTS.md, docs/running.md:every stop]
estimate_lines: 280
easy: false
---

# Make AGENTS.md quicker for an agent to act on: rules first, a command map, and the failures we hit this week

The user asked on 2026-12-05 for an AGENTS.md that is more helpful for agents. Today it is 374 lines of prose. An agent has to read all of it to find the rule that applies, and long list items mix several rules in one line, six of them over 400 characters. The failures the swarm hit on 2026-12-04 and 2026-12-05 are not in it at all, so every agent rediscovers them.

Restructure AGENTS.md, keeping every rule it states today (move a rule, never drop one; a rule may move to the docs/ page that already states it in full, with a one-line pointer left here):
1. **Before you start**: the four checks, as now.
2. **Rules you must not break**: one rule per line, imperative, each with its reason in a few words and a link to the doc that has the detail. Group by who it binds (every agent, builders, review agents, the lead).
3. **Commands**: a compact map of swarm.sh commands to what each is for, one line each, linking docs/reference.md for the full form. Drop the long prose bullets it replaces.
4. **When something goes wrong**: an "if you see X, do Y" list for the failures of 2026-12-04 and 2026-12-05:
   - "Not logged in · run /login" on an agent, on Bedrock or Foundry: close the pane and start a fresh session, since /login does nothing there.
   - `swarm.sh review` refuses with "also has https://github.com/<old-owner>/<repo>/pull/<n>" after a repo move: pass both URLs.
   - "API rate limit exceeded" (HTTP 403): wait for the reset `gh api rate_limit` names. Use the GraphQL budget for a PR create if REST is spent.
   - "Your computer went to sleep mid-response": resume the agent with `swarm.sh tell <agent> resume <file>`.
   - A reviewed green PR that conflicts at merge in a list file (docs/port/*.tsv, tests/*_list.txt): pull, merge origin/main, keep both sides, push.
   - The guard refusing a merge that is "joined to another command" or "written to a file": run `swarm.sh merge <url>` alone, and write text that quotes a merge with the Write tool.
   Write each as it stands at this PR's base, and say which story fixes it where one does.
5. **Working on this repository**: the layout and the before-a-PR steps, as now, tightened.

Keep it accurate to the code: tests/doc_check_test.sh must pass, and every command, setting and file it names must exist. AGENTS.md is a shared file, so this PR changes it in one go.

**Done when:**
- AGENTS.md has the five sections above in that order.
- Every rule in today's AGENTS.md is still stated in AGENTS.md or in the doc it now points to: the PR body lists each moved rule with where it went.
- The "When something goes wrong" section has the six entries above.
- No line outside a code block is over 300 characters.
- tests/doc_check_test.sh passes, and every relative link resolves to a file in the repo.
