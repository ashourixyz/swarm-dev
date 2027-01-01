---
kind: code
status: ready
depends_on: []
touches: [scripts/pre-commit, templates/pre-commit, "templates/ci/ci.yml:board-only job", ".github/workflows/ci.yml:gitleaks job"]
estimate_lines: 120
easy: false
---

# Refuse a commit or a PR that adds a file under .swarm/

`.swarm/` holds a project's local state: briefs, logs, messages and records of the user's work.
Only the `.gitignore` line that `swarm.sh init` writes keeps it out of git (`internal/initproject/board.go`, `boardIgnoreState`).
Nothing refuses a commit when that line is missing, or when a file is added with `git add -f`.
The agreed epic `nothing-waits-unnoticed` leaves this check to one backlog story, this one.

Two layers, since a local hook can be skipped with `--no-verify`:

- Both pre-commit hooks, this repo's `scripts/pre-commit` and the `templates/pre-commit` that `init` installs, refuse a staged path under `.swarm/` at the repo's root, before any other check. The message names the paths and how to unstage them.
- A CI step, in this repo's `ci.yml` and in the template `init` writes, fails when the commit under test tracks any path under `.swarm/`. It goes in a job that already runs on every PR, board-only PRs too, so no required check or repo setting changes.

Removing a tracked `.swarm/` file must still be allowed, since that is the fix. `.claude/swarm/` is a different folder and stays allowed.
A project that already has the hook keeps its own copy: say in the docs how it gets the new one.

**Done when:**

- A test runs each hook in a scratch repo: it refuses a forced add under `.swarm/`, in the main checkout and in a linked worktree, and it refuses one with the `.gitignore` line missing.
- The same test shows that each hook lets through the removal of a tracked `.swarm/` file, and a file under `.claude/swarm/`.
- A test runs the CI step's command on a tree that tracks a `.swarm/` file, where it fails and names the path, and on one that does not, where it passes.
- A test fails when either workflow loses the step, or when the step sits in a job that a board-only PR skips.
- The docs that describe the hook and the CI workflow say what is refused.
