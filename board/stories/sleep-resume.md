---
kind: code
status: ready
fix: true
touches: [bin/lib/lifecycle.sh:prompt_lines, bin/lib/lifecycle.sh:wait_lead_resume, docs/reference-lead.md:prompt, tests/wait_lead_test.sh]
estimate_lines: 160
easy: false
---

# `wait --lead` resumes an agent whose turn was cut off by the Mac going to sleep

On 2026-12-05 the lead's Mac slept from about 04:00 to 07:30 UTC. Agents that were mid-turn stopped on "API Error: Your computer went to sleep mid-response. The response above may be incomplete." with "Resend your message to try again" in the input box, and waited there. Among them were the port-board-readers planner and the bedrock-login-exit builder, which had just opened https://github.com/ashourixyz/swarm-dev/pull/1284. Nothing resumed them until the lead read every pane by hand.

When `wait --lead` (prompt_lines) reads an agent's pane and its last turn ends on that sleep line, it sends the agent one resume itself, with `swarm.sh tell <agent> resume <file>` and a file that says the Mac slept and to re-check the state it was acting on before repeating any step. It sends it once per stop, the way it already resumes an API-error stop, and logs it. A second sleep stop on the same agent after a resume gets one more resume, at most once per poll.

**Done when:**
- A fixture agent pane whose last lines are the sleep error and the "Resend" prompt gets one resume tell from `wait --lead`, and the queue line says it was resumed.
- The same pane on the next poll, with no new turn, gets no second tell.
- A pane with an ordinary idle prompt gets no tell.
- Each case is in tests/wait_lead_test.sh and fails when its part of the fix is removed (proved on a worktree copy, as AGENTS.md says).
