---
kind: chore
status: blocked
epic: v041-fixes-speed
fix: true
depends_on: []
needs: the epics this one waits on (): this epic is planned ahead of them, so every story waits until they land
touches: [.github/workflows/ci.yml:shellcheck job, AGENTS.md:shellcheck CI sentence]
estimate_lines: 60
easy: true
---

# shellcheck checks only the changed shell files on a PR, and all of them in the merge queue

The shellcheck job (.github/workflows/ci.yml:17-44) runs shellcheck over every shell file on every PR and merge group: 4.6 minutes median on 2026-12-07. On a pull_request, it lists the changed files that are in its glob (`git diff --name-only --diff-filter=d` against the PR's base, fetch-depth 0 is already set) and checks only those, nothing when there are none; on merge_group and push it checks all, as today. The job's py_compile and make check steps stay. A CI workflow, not swarm code: AGENTS.md's Go-first rule does not reach it. The PR quotes the job's median time over the last 10 PR runs (before) and its time on this PR (after).

**Done when:**
- (1) The PR's own shellcheck job passes in under 1 minute and its log lists the files it checked. (2) The selection step, run locally with GITHUB_EVENT_NAME=merge_group, lists every file in the glob, and with pull_request lists only the branch's changed ones. (3) zizmor passes. (4) AGENTS.md's CI paragraph says shellcheck checks changed files on a PR, its own sentence.
