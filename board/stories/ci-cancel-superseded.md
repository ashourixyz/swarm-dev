---
kind: code
status: ready
fix: true
depends_on: []
touches: [.github/workflows/ci.yml:concurrency, .github/workflows/go.yml:concurrency, .github/workflows/macos.yml:concurrency, .github/workflows/diff-run.yml:concurrency, .github/workflows/speed.yml:concurrency, .github/workflows/build-check.yml:concurrency, .github/workflows/zizmor.yml:concurrency]
estimate_lines: 40
easy: false
---

# A push to a PR cancels the CI runs of its older head

Every push to a PR starts about seven workflows, and the runs of the head before it go on, or keep waiting for a runner, though nothing reads them.
On 2026-12-19 the runners were backed up for most of the day, with up to 147 runs queued. The lead cancelled superseded runs by hand three times, 64 in all, PR runs of old heads among them.
The user agreed this story that day.

Give each workflow that runs on `pull_request` a `concurrency` group keyed by the workflow and the PR number, with `cancel-in-progress` true for `pull_request` events only.
A run on `merge_group`, `push`, `schedule` or `workflow_dispatch` is never cancelled by it and never waits on another: key those by the run's own id.
release.yml keeps its own group.

**Done when:**
- On this story's PR, a second push while the first head's runs are queued or running ends those as cancelled, and the new head's runs go on. The PR links both.
- A test reads the workflow files and goes red when one that runs on `pull_request` has no such group, or would cancel a `merge_group` or `push` run. The PR quotes its FAIL line with the fix reverted.
- `swarm.sh wait-pr --head <new>` and the review agent's reads take only the new head's runs, so a cancelled run of the old head is never read as a red. The PR says which existing test covers it, or adds one.
- zizmor and actionlint, where CI runs it, pass.
