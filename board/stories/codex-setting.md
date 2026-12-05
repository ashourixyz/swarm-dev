---
kind: code
status: ready
risk: high
depends_on: [review-agent-no-codex]
touches: [bin/swarm.sh:CONFIG_KEYS, bin/swarm.sh:CFG_codex, bin/swarm.sh:codex_review, bin/lib/build.sh:build_brief, bin/lib/build.sh:codex_rule, bin/lib/build.sh:review_brief, docs/method.md:settings, docs/reference-building.md:codex, README.md:codex, AGENTS.md:codex, docs/port/, tests/config_test.sh, tests/codex_off_test.sh]
estimate_lines: 300
easy: false
---

# A `codex = on | off` setting, with the PR's review bot in codex's place when off

The user asked for this on 2026-12-04. Some projects already have a review bot on their PRs, so codex's review duplicates it. Add a config key `codex`, `on` by default.

With `codex = off`:

- The builder's brief runs no `codex-review`. Its PR body says `codex: off (review bot)` where the codex loop record would go.
- `swarm.sh codex-review` exits 0 and prints `codex skipped: off`, so a hand-written call does nothing.
- The review agent triages the repo's review bot in codex's place. It waits for a bot review on the PR's head, bounded by `codex_minutes`. Then it reads both comment stores, `issues/<n>/comments` and `pulls/<n>/comments`. Each bot finding is fixed or declined the same way a codex finding is, logged with `log-finding --reviewer ci`. When no bot review comes within the bound, the round goes on without one and the handover says `no review bot review on <sha>`.

This changes only code review. The planning passes that run codex (`/hld`, `/epic`, `/plan-epic`, `/plan-hld`) are out of scope.

`codex` is a new key. Do not reuse the removed `review_bot` key. Add its row to docs/method.md's settings table, and add the `SWARM_` or port list rows docs/port/README.md asks for.

**Done when:**
- `swarm.sh config codex` prints `on` with no setting, and an unknown value such as `codex = maybe` fails config loading with a message naming the key. Both are in tests/config_test.sh.
- With `codex = off`, the builder's brief names no `codex-review`, and `swarm.sh codex-review main` prints `codex skipped: off` and exits 0 without starting codex (a codex stub on PATH logs no call). This is in tests/codex_off_test.sh.
- With `codex = off`, the review agent's brief tells it to triage the review bot's comments from both stores, and names the `codex_minutes` bound. A test pins it.
- With `codex = on`, both briefs are as review-agent-no-codex left them, pinned by a test.
- Each test goes red when its part of the fix is removed (proved on a worktree copy, as AGENTS.md says).
