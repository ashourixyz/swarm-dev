---
kind: code
status: blocked
risk: high
depends_on: [codex-setting]
touches: [bin/swarm.sh:CONFIG_KEYS, bin/swarm.sh:CFG_merge_costs, bin/lib/merge.sh:merge_hold, bin/lib/merge.sh:pr_held, bin/lib/merge.sh:merge_pr, docs/method.md:settings, docs/reference-merging.md:costs, AGENTS.md:merge, README.md:merge, commands/swarm.md:costs, docs/port/, tests/merge_costs_setting_test.sh]
estimate_lines: 250
easy: false
---

# A `merge_costs = on` setting that lets `swarm.sh merge` merge a `costs: money` PR

The user asked for this on 2026-12-04. Today `swarm.sh merge` holds every PR whose story, or a story it stacks on, has `costs: money` (or any `costs:` value but `none`). It holds them on every route: story merges, `--board` (including a board PR that changes a `costs:` line) and `--release`. Some projects want the swarm to merge those PRs unasked.

Add a config key `merge_costs`, `off` by default. It works the way `merge_protected` does:

- It applies only under `merge = agent`. Under `merge = human` it changes nothing. The setting is the user's to set, never the swarm's.
- With it on, `swarm.sh merge` does not hold a PR for `costs:`. It names the story and its `costs:` value and the setting on one line, then merges. It holds nothing else back: CI, the review gate, dropped lines, the protected-path hold (unless `merge_protected` is on too) and the guard hook all stay.
- The `held:` line and event for `costs:` (`hold=money`) are unchanged when the setting is off.

`commands/swarm.md` says in several places that a `costs: money` PR "stays the user's, grant or not". Each of those lines must say the setting is the exception. Add the key's row to docs/method.md's settings table, next to `merge_protected`, and add the `SWARM_` or port list rows docs/port/README.md asks for.

**Done when:**
- `swarm.sh config merge_costs` prints `off` with no setting, and an unknown value fails config loading with a message naming the key.
- With `merge = agent` and `merge_costs = on`, a fixture story PR with `costs: money` merges, and the output names the story, its `costs:` value and `merge_costs`.
- The same fixture with `merge_costs` off is held with `hold=money`, as today.
- With `merge = human` and `merge_costs = on`, the same fixture is still held.
- A `--board` PR that changes a `costs:` line merges with the setting on, and is held with it off.
- Each case is in tests/merge_costs_setting_test.sh and fails when its part of the fix is removed (proved on a worktree copy, as AGENTS.md says).
