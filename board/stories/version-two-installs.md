---
kind: code
status: ready
fix: true
touches: [internal/oldversion/oldversion.go:lastVersions, internal/oldversion/oldversion_test.go]
estimate_lines: 100
---

# Read an agent's version only from lines swarm.sh wrote, not from hook events

Fixes https://github.com/ashourixyz/swarm-dev/issues/2139.

`internal/oldversion` takes an agent's version from the last `events.tsv` line written from its pane (oldversion.go:193). With two swarm-dev installs enabled, the other install's hooks write lines from the same pane with their own `version=`, so `status` says an agent started by 0.47.2 runs 0.32.0 and suggests `swarm.sh upgrade`, which cannot fix it.

Take the version only from the lines `swarm.sh` itself writes for the agent (its start and later commands), skipping lines a hook wrote (incident lines from the guard and the other hook events). If the hook lines' version differs from the agent's, `status` says so on its own line: `hooks on <v>, swarm.sh on <w>: more than one swarm-dev install may be enabled (claude plugin list)`, and suggests no upgrade for it.

**Done when:**
- An oldversion_test.go case: a pane with a start line at 0.47.2 and a later guard incident line at 0.32.0, installed 0.47.2: no old-version line, and one hooks-differ line naming both versions. Falsified by reverting: `on 0.32.0 (installed 0.47.2)` comes back.
- An agent whose own start line is older than the installed version is still named, as today.
