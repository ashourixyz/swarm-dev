---
kind: code
status: later
touches: [AGENTS.md:Working on this repository, bin/swarm.sh:CONFIG_KEYS, docs/method.md:settings table, tests/config_test.sh:keys folder]
estimate_lines: 300
easy: false
---

# Shared registries that many stories add to become one file per entry

Stories clash when their `touches` name the same file part. Over the 30 days to 2026-12-06, clash holds came to about 220 hours. Many clashes are on registries where each story adds one entry to a shared line or table: `bin/swarm.sh:CONFIG_KEYS`, docs/method.md's settings table, and the like. List files that merge already unions are handled by list-file-no-clash. These registries are not lists merge can union: two PRs that each extend `CONFIG_KEYS` conflict on the same line.

The Go port already avoids this: each command registers from an init in its own file under cmd/swarm/, so two stories adding commands never touch the same file. Apply the same design to the busiest bash registries:
1. Count first, from `flow holds` over the last 30 days, the clash minutes per file part, and pick the registries behind most of them.
2. For each, move to one file per entry in a folder (for example, one file per setting naming its key, default and doc line). The registry is then read from the folder in a fixed order, and its output (the settings table, `swarm.sh config`) stays byte for byte as today.
3. Add a rule to AGENTS.md § Working on this repository: a new registry that many stories will add to is a folder of one file per entry, never one shared line or table.

Stay within bash 3.2 and the speed check: reading the folder must not add a process start per entry on the default path.

`later` until the user starts it: they asked to file it on 2026-12-06.

**Done when:**
- The PR body names the registries chosen, with their clash minutes from `flow holds`.
- `swarm.sh config` and the settings table print the same as before, byte for byte, from the folder. This is in tests/config_test.sh.
- Two stories that each add a setting touch only their own files, so they do not clash.
- The speed job shows no slowdown past its bar on `usage` and `config`.
- AGENTS.md carries the rule.
