---
kind: code
status: ready
depends_on: []
touches: [cmd/swarm/settings_load.go, bin/ported/_settings-load, internal/config/, bin/swarm.sh:load_settings]
estimate_lines: 180
easy: false
---

# swarm.sh reads its settings through the binary, so no story shares load_settings

`swarm.sh optimise` on 2026-12-09 found `bin/swarm.sh:CONFIG_KEYS` held 2 stories for 687 minutes in clash holds in 30 days. The keys already come one file each from `bin/settings/`, but every story that adds or changes how a setting loads edits the bash function `load_settings` (bin/swarm.sh), so they clash. `internal/config` already reads the same files in Go.

Have `load_settings` call a binary entry, `_settings-load`, that reads `bin/settings/` through internal/config and prints the values, sources, checks and rows bash needs, in one pass. bash keeps only the call and the assignment of what it prints. A new setting then needs only its own file.

**In Go:** new logic lands in Go, as a binary entry under `cmd/swarm/` with its marker in `bin/ported/` and its rules in a package under `internal/`; the bash it replaces keeps only the call, as AGENTS.md asks while the port runs.

**Done when:**
- `swarm.sh config` and `config --table` print the same as before for every setting (a test compares them on the repo's own settings).
- Adding a setting file needs no bash change: a test adds a fixture setting and reads it back through `swarm.sh config`.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.
