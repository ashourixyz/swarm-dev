---
kind: code
status: ready
fix: true
depends_on: []
touches: [bin/lib/merge.sh:watch_repos, bin/lib/board.sh:watch scope, internal/watch/]
estimate_lines: 120
easy: false
---

# watch --epic skips a lead story's repo, and a repo with no clone, instead of exiting

https://github.com/ashourixyz/swarm-dev/issues/1692. On a board kept outside any repo, a `kind: lead` story that only edits the board names the board itself as its `repo:`. `swarm.sh watch --epic <epic>` then exits at once with `no repo at <repos_dir>/<name>` (repo_dir in bin/swarm.sh), because watch_repos resolves every story's repo in `die` mode (bin/lib/merge.sh). Four conductors hit it over two days and fell back to naming the code repos by hand, and a watch run that way never prints `epic-done`.

When watch --epic builds its repo list, leave out the repo of a `kind: lead` story, since no agent builds it, and warn about (and skip) any other repo that has no clone, naming it, rather than exiting. epic-done must still fire once every story has left the board.

**In Go:** new logic lands in Go, as a binary entry under `cmd/swarm/` with its marker in `bin/ported/` and its rules in a package under `internal/`; the bash it replaces keeps only the call, as AGENTS.md asks while the port runs.

**Done when:**
- A test with an epic whose lead story names a repo that has no clone: watch --epic starts, watches the code repos, prints no `no repo at` exit, and prints `epic-done` once the epic's stories leave the board.
- A test with a code story whose repo has no clone: watch --epic warns naming it and watches the rest.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.
