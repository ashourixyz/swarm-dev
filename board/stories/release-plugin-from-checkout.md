---
kind: code
status: ready
fix: true
touches: [bin/swarm.sh:plugin_id, tests/update_test.sh]
estimate_lines: 100
easy: false
---

# A release merged from a git checkout updates the plugin that is installed, not swarm-dev@swarm-dev

`plugin_id` in bin/swarm.sh names the plugin from swarm.sh's own path (`plugins/cache/<marketplace>/<plugin>/<version>`). Any other path, such as a git checkout, leaves the default `swarm-dev@swarm-dev`. On 2026-12-06 the lead ran `bin/swarm.sh merge --release --upgrade` from the main checkout, to use release-through-queue before it shipped. The release merged and published, but the plugin update then ran `claude plugin update swarm-dev@swarm-dev`. Only `swarm-dev@swarm-dev-pre` is installed on that machine, so the update failed (`Plugin "swarm-dev" is not installed`) and no agent was upgraded. It also refreshed a `swarm-dev` marketplace entry left from before the repo moved.

When swarm.sh runs from outside the plugin cache, read which swarm-dev install Claude Code has (its installed-plugins record under CLAUDE_CONFIG_DIR, or `~/.claude`). With exactly one, use its plugin and marketplace. With none or more than one, the release's plugin update prints a `warning:` naming them and the `claude plugin update <name>` to run, and updates nothing. A swarm.sh inside the cache works as today. Keep the default path free of new process starts: read the file only when a release's update needs the name.

**Done when:**
- From a fake checkout with one install recorded as `swarm-dev@swarm-dev-pre`, the release's update step names `swarm-dev@swarm-dev-pre` and its marketplace. This is in tests/update_test.sh.
- With two installs recorded, or none, it updates nothing and prints the warning naming them.
- A swarm.sh under `plugins/cache/<marketplace>/<plugin>/<version>` still names its own plugin, with no file read.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
