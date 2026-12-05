---
kind: code
status: ready
fix: true
touches: [bin/lib/lifecycle.sh:prompt_lines, docs/reference-lead.md:prompt, commands/swarm.md:prompt, tests/wait_lead_test.sh]
estimate_lines: 120
easy: false
---

# On Bedrock, a logged-out agent's exit says to restart it, not to run /login

From the v0.33.0 retro. On 2026-11-25 every builder's inherited Bedrock token expired, and the swarm stalled for 9 days with nothing merged. `swarm.sh wait --lead` printed `prompt: <agent> (login), exit: the user runs /login, then swarm.sh tell <agent> resume <file>` (bin/lib/lifecycle.sh:4241). On Bedrock (`CLAUDE_CODE_USE_BEDROCK` set in the session that runs `wait --lead`), /login does nothing and a resume keeps the dead token. The fix that worked was closing the pane and starting a fresh agent, which takes the lead's live token.

With Bedrock on, the login line's exit names that instead: for a builder of a ready story, `herdr pane close <pane>`, then `swarm.sh restart <slug>`; for any other agent, close its pane and start it again the way a stuck agent is restarted (commands/swarm.md's restart rule). With Bedrock off, the line is as today.

**Done when:**
- With `CLAUDE_CODE_USE_BEDROCK=1` and a fixture builder pane showing "Not logged in · run /login", `wait --lead` prints a `prompt: ... (login)` line whose exit names `herdr pane close` and `swarm.sh restart <slug>`, and does not name /login.
- Without it, the same fixture prints today's /login exit.
- Both cases are in tests/wait_lead_test.sh and fail when the fix is removed.
