---
kind: code
status: blocked
epic: port-release
risk: high
port: true
depends_on: [release-confirm-go, agent-projects-go, plugin-starts-go, patch-rules-go, readers-exit]
needs: release-confirm-go: Confirmed, Files and the unmet kinds; agent-projects-go: AgentProjects; plugin-starts-go: iface.Plugin's Claude and Script, and the stop grace; patch-rules-go: Deps; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/release/upgrade.go, internal/release/upgrade_test.go, internal/release/testdata/upgrade.json, docs/port/swarm-names.tsv:SWARM_PROJECT row]
estimate_lines: 300
easy: false
---

# Go that nothing runs yet: the release's plugin update and its move of the running agents

Needs release-confirm-go (Confirmed, Files, the unmet kinds), agent-projects-go (AgentProjects), plugin-starts-go (iface.Plugin: Claude, Script, the stop grace); patch-rules-go (port-release-gates): Deps. Listed for the user: the epic lists release_upgrade's port under the carve-out. Ports release_upgrade and release_move (bin/lib/merge.sh:3409-3485) rule for rule, each line as bash prints it. Its input is one struct: owner/repo, merge commit, version, whether CI on the base is green, base, the checked flag, the upgrade flag, the exact commit (RELEASE_EXACT, passed on to Confirmed), the wait, poll and upgrade-start-wait raw values, PLUGIN, MARKETPLACE, PLUGIN_CACHED, plugin.Repo's answer or failure (the own-repo check, with release_upgrade's own two lines: no repository, and another repo), plugin.Installed's ID or why, the PATH (plugin.ReleasePath's), RESUME_DIR, the project dir, a terminal flag and a reader for the answer. Then: the new copy's path under CLAUDE_CONFIG_DIR or ~/.claude, and the hint; CI on the base not green; no checked flag (the refused: line); Confirmed with Files through Script (`bash <home>/scripts/build.sh --list`, stdout alone, stderr dropped) and the five unmet warnings; the unnamed warning; the two claude updates through Claude, each within PLUGIN_UPDATE_WAIT (300 s) with grace 0, as within KILLs at once, stdin closed, the second only once the first succeeds; the new copy checked through the store; AgentProjects; the commands shell-quoted as bash's printf %q writes them; Move: --upgrade, no terminal, the prompt on stderr and the answer (y or yes, any case); each project's `bash <new> upgrade` with SWARM_PROJECT and PATH set through Script, output merged and printed, within the upgrade start wait (UPGRADE_START_WAIT 120 s when the raw value is empty; at least 1 s, as within has it), grace 0, and the cut, failed and already-runs warnings; the restart line naming the other projects. A stop (the context cancelled by a signal) ends Upgrade at once and returns it, so the entry exits 128+N. Every other outcome is a line, and it never fails the merge. upgrade.go names SWARM_PROJECT, so docs/port/swarm-names.tsv's SWARM_PROJECT row gains it. Unexported names start with upgrade. Testdata recorded from the bash into internal/release/testdata/upgrade.json.

**Done when:**
- `go test ./internal/release/` passes with fakes for Plugin, CodeHost, Store and AgentRunner, each want as the bash gave it: each early stop; each unmet kind; the exact commit passed to Confirmed; the update failing (no agent moved); no new copy; no terminal; an answer of no and of yes; --upgrade over three projects (0, the cut, exit 3, already runs); herdr failing; a stop during the second claude update (no agent moved, the stop returned).
- On a worktree copy without .git each break fails a case, and the PR quotes the FAIL lines: the second claude update run after the first fails; the cut read as a failure; a project path with a space quoted without %q's rules.
- `go test ./internal/layers/` and tests/port_swarm_names_test.sh pass.
