---
kind: code
status: ready
fix: true
touches: [bin/swarm.sh:CONFIG_KEYS, bin/swarm.sh:policy, docs/method.md:min_model, docs/reference-models.md:min_model, tests/policy_test.sh]
estimate_lines: 140
easy: false
---

# A min_model setting keeps every build at or above a model, and chore builds on Sonnet by default

`swarm.sh policy chore` prints `claude haiku medium`. A user of another swarm saw Haiku builds invent GitHub Action SHAs and stop on permission prompts, so they write every story as `kind: code` to avoid it. There is no way to set a floor. A user of another swarm reported this on 2026-12-06. The user asked to ship it in the next release.

Add `min_model` (`haiku`, `sonnet`, `opus` or `fable`; default `sonnet`). `swarm.sh policy <role>` raises any role below it to it, keeping the role's effort. So with the default, chore builds on Sonnet, and a board can set `min_model = haiku` to keep today's behaviour. escalate_ladder rungs below the floor are skipped.

**Done when:**
- With no line, `swarm.sh policy chore` prints sonnet. With `min_model = haiku` it prints haiku, and with `min_model = opus` every role prints opus or higher. A bad value fails at load, naming the line. These are in tests/policy_test.sh, or the test file that covers policy today.
- The setting is in CONFIG_KEYS, docs/method.md's settings table and docs/reference-models.md.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
