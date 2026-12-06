---
kind: code
status: later
touches: [bin/lib/build.sh:conduct brief, bin/lib/lifecycle.sh:conductor handover, docs/reference-building.md:conductors, tests/conductor_handover_test.sh]
estimate_lines: 260
easy: false
---

# Conductors cost less by re-reading less, while staying on Opus

`swarm.sh flow --since 2026-11-06` (run 2026-12-06) priced conductors at $2,689 over 93 agents at list price, more than half the builders' $4,723 over 329, and about twice the review agents' $1,433 over 666. Their tokens are almost all re-read context: 2.0 billion cache-read input tokens against 4.8 million output tokens. A conductor's session lives as long as its epic and wakes on every watch, wait and note, so each wake re-reads everything before it. Conductors make the calls that need a strong model (when to give up on a builder, how to read a stop, what to report), so the user wants them to stay on `opus high` (2026-12-06).

Measure first: from the session logs, the tokens per conductor wake, and the share of wakes that ended with no action (no command beyond re-arming a wait). Then cut the re-reading:
- A conductor whose context passes a size, set as `conductor_handover_tokens`, writes a handover (as `swarm.sh upgrade` already has it write) and is restarted on it in a fresh session, keeping its inbox.
- A wake that needs nothing from the conductor (a watch line for another epic's PR, a poll with nothing new) is dropped before it reaches the session, where the code can tell.

Keep the conductor's model and effort as they are.

`later` until the user starts it: they asked to file it on 2026-12-06.

**Done when:**
- The PR body gives tokens per wake and the no-action share before the change, from the session logs, and the same after on at least one epic.
- A conductor past the size writes its handover and comes back in a fresh session that carries on: the handover names its open stories and inbox, and a stand-in test shows the restart. This is in tests/conductor_handover_test.sh.
- A wake with nothing for the conductor reaches no session, in a stand-in test.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
