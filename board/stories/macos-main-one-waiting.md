---
kind: chore
status: ready
depends_on: []
touches: [.github/workflows/macos.yml:concurrency, AGENTS.md:macos.yml, docs/reference-merging.md:macos.yml, tests/workflow_triggers_test.sh:WANT_MACOS]
estimate_lines: 26
easy: true
---

# Only one macOS run on main at a time, and only the newest waits

Every push to main ran the whole macOS suite, about 22 minutes of runner time each. The merge queue's own macOS jobs waited 20 to 35 minutes behind those runs on 2026-12-30.

The lead has built this already: https://github.com/ashourixyz/swarm-dev/pull/3197, in the worktree `macos-main-one-waiting`. Do not start a new build. Its first commit had a codex pass; the second, which makes the test pass under both bash 3.2 and bash 5.2, has had no review.

**Scope:**
- `.github/workflows/macos.yml` puts main's push runs in one concurrency group, so one runs and only the newest waits. Pull request and merge queue runs keep the groups they have.
- `tests/workflow_triggers_test.sh` pins the new group. AGENTS.md and docs/reference-merging.md say that a push to main may have no macOS run of its own.

**Done when:**
- `tests/workflow_triggers_test.sh` passes on the PR and fails on main's `macos.yml`.
- No merge queue or pull request run can be cancelled or made to wait by a run on main.
