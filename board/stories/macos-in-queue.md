---
kind: code
status: ready
fix: true
touches: [.github/workflows/macos.yml, AGENTS.md:macos-tests, docs/reference-merging.md:required checks]
estimate_lines: 60
easy: true
---

# `macos-tests` runs on the merge queue and on main, not on every PR push

GitHub runs at most 5 macOS jobs at once for the account. Every push to every PR asks for one `macos-tests` job, so with many PRs open, macOS jobs queue behind each other. On 2026-12-04 and 2026-12-05 several waited long enough to be cancelled (https://github.com/ashourixyz/swarm-dev/pull/1238, https://github.com/ashourixyz/swarm-dev/pull/1241). Since 2026-12-05, main has a merge queue: every PR is tested again on its merge group before it lands. The user asked on 2026-12-05 for the port to go faster.

Run `macos-tests` on `merge_group` and on `push` to main, and not on `pull_request`. It stays a required check, so the merge queue cannot land a PR until it passes on the merge group. A PR's own checks then no longer wait on a macOS runner. AGENTS.md says when macos-tests runs.

**Done when:**
- .github/workflows/macos.yml triggers on `merge_group` and `push` to main, and not on `pull_request`.
- The ruleset's required `macos-tests` check is met by the merge-group run: the PR body shows one PR's queue run with macos-tests green, and its own PR checks with no macOS job.
- zizmor passes on the workflow.
- AGENTS.md's macos-tests line says it runs on the merge queue and on main.
