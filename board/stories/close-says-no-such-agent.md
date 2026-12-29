---
kind: code
status: ready
fix: true
depends_on: []
touches: [cmd/swarm/close.go:runClose, internal/closepanes/panes.go:CloseTabs, internal/closepanes/panes_test.go, cmd/swarm/close_test.go, tests/close_test.sh:no such agent]
estimate_lines: 45
easy: true
---

# swarm.sh close says so when it finds no such agent

Needs nothing. Fixes https://github.com/ashourixyz/swarm-dev/issues/2584. The PR body has `Fixes #2584`, so the merge closes it.

`close`, `wait` and `tell` map a full name to the one cut at 32 characters already. What is left: `swarm.sh close <name>` with no pane and no record of that name, such as `skeptic-<story>` without its epic, prints nothing and exits 0, so the lead thinks the pane closed. Print one line on stderr that no pane or record was found for the name and that `swarm.sh status` lists the names. Keep the exit code, and print nothing from `_close-agent`, which reconcile runs. Closing a story's builder that is closed already but whose build is still cleared prints no such line.

**Done when:**
- A mistyped name prints the line; a name with a pane, a cut name, a story with a build to clear, and `_close-agent` do not. A test for each.
- One test covers `tell` with a name over 32 characters.
