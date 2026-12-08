---
kind: code
status: ready
epic: v041-fixes-speed
fix: true
depends_on: []
touches: [internal/oldversion/, cmd/swarm/old_version.go, bin/ported/_old-version, bin/lib/lifecycle.sh:status old-version line, tests/status_old_version_test.sh, docs/reference-lead.md:status]
estimate_lines: 160
easy: true
---

# status names each running agent still on an older plugin version

On 2026-12-08 the backlog conductor was still on 0.39.0 a day after the update to 0.40.0: `swarm.sh upgrade` had not moved it, and nothing told the lead. Its old unblock then hung for 18 hours. The lead found the version only from the path of a hung process, since herdr's agent list carries no version. Every events.tsv line already ends with the writer's `version=<v>`.

In Go, a new entry `_old-version` (rules in internal/oldversion, reading through the store) that `swarm.sh status` calls:
- For each agent herdr lists as running in this project, it takes the `version=` of that agent's last events.tsv line (by the agent's name or its pane), and compares it with the installed version swarm.sh reports.
- `status` prints one line per agent on an older version, `old version: <agent> on <v> (installed <installed>), exit: swarm.sh upgrade`, under Needs a look, sorted by agent name; nothing when every agent is current.
- An agent with no events.tsv line is left out, not guessed.

**Done when:**
- A test with two running agents, one whose last line says the installed version and one an older one, prints exactly one `old version:` line for the older agent; with both current it prints none.
- An agent with no events line prints nothing.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.
- gofmt, go vet, go test ./... (internal/layers included) and scripts/select-tests.sh --run pass.
