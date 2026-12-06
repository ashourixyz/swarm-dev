---
kind: code
status: ready
fix: true
touches: [.github/workflows/ci.yml:config check, tests/config_test.sh:ci config check]
estimate_lines: 60
easy: true
---

# CI fails a PR whose .claude/swarm/config does not load

On 2026-12-05 https://github.com/ashourixyz/swarm-dev/pull/1310 set `sonnet_share = 0.3`. Every check passed, and the PR merged. Then every `swarm.sh` call in the project failed with `sonnet_share must be a non-negative whole number, not '0.3'`, until https://github.com/ashourixyz/swarm-dev/pull/1323 set it to 3. The loader caught the bad value, but only after the merge.

Add a CI step that loads the PR's own `.claude/swarm/config` with `swarm.sh config`, with SWARM_PROJECT pointed at the checkout and nothing else reached, and fails on a non-zero exit, printing the loader's line. It runs on every PR and in the merge queue, and it is quick. It fits the `test` job or a step before it, whichever keeps the required checks as they are.

**Done when:**
- A PR whose config has `sonnet_share = 0.3` fails the step, and its log shows the loader's line. The PR body says how this was shown (a test run in CI, or the step run locally on a copy).
- The step passes on main's config.
- If the step calls a helper in a test file, tests/config_test.sh has a case that fails when the helper stops failing on a bad value (proved on a worktree copy, as AGENTS.md says).
