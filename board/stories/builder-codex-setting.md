---
kind: code
status: ready
fix: true
touches: [bin/settings/builder_codex, bin/lib/build.sh:builder brief, docs/method.md:builder_codex, tests/codex_test.sh:builder off]
estimate_lines: 120
easy: false
---

# A builder_codex setting skips only the builder's codex pass, and keeps codex on plans

`codex = off` turns codex off for builders and for plans. A repo with a review bot wants codex on its plans but not on every builder (issue https://github.com/ashourixyz/swarm-dev/issues/1234, and a user of another swarm). Filed for v0.39.0 on 2026-12-06, at the user's request.

Add `builder_codex = on | off`, default on. With off, the builder's brief drops the codex loop and the review agent triages the bot's comments as under `codex = off`, while plan reviews still run codex.

It lands in Go where the code it changes is ported or being ported (AGENTS.md's Go-first rule); a fix to bash not yet ported stays small and says which port story picks it up.

**Done when:**
- With builder_codex = off the builder brief has no codex line and a plan still runs codex-review; with on, both as today. This is in tests/codex_test.sh.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
