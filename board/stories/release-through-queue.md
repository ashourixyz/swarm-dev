---
kind: code
status: ready
fix: true
touches: [bin/lib/merge.sh:release queue, docs/reference-merging.md:Merge queue, tests/merge_release_queue_test.sh]
estimate_lines: 220
easy: false
---

# swarm.sh merge --release goes through the merge queue while the queue is empty

On a base that requires a merge queue, `swarm.sh merge --release` refuses (bin/lib/merge.sh, the `--release: <base> requires a merge queue` refusal) and tells the user to merge the release PR by hand. The reason is sound: a PR queued behind the release could land in the same push, and the release workflow could tag the wrong commit. `merge_admin = on` cannot help, since `ci_gate admin` refuses a base with a `merge_queue` rule. So on swarm-dev's own repo, whose main has had a queue since 2026-12-05, every release waits for the user. v0.35.0 waited about 5 hours, and its first queue run dropped it on a flaky test.

Let `merge --release` join the queue, safely:
- Join only when the queue is empty, read just before the enqueue. Otherwise refuse, naming the PRs in it, and say to run the same command again once they have landed.
- While the release is queued, hold the swarm's other merges in this project: take merge's lock for the whole wait, so no `swarm.sh merge` here enqueues behind it.
- Once it merges, check that the release's own merge commit is the one `v<version>` names. If it is not, print a `warning:` naming both commits and publish nothing further.
- If the queue drops the release on a failed check, print the failed checks with the exit merge uses for a red head today. Re-run nothing.
- Then go on as today: wait for CI on the base, check the release (the tag, its five files uploaded, `prerelease` at the tag's commit), update the plugin and, with `--upgrade`, start the agents' upgrade.

**Done when:**
- With a fake gh whose queue is empty, `merge --release` enqueues the PR and waits for its merge, then goes on to the release checks. With a queue holding another PR, it refuses, naming that PR, and enqueues nothing. These are in tests/merge_release_queue_test.sh.
- A second `swarm.sh merge` started while the release is queued waits on the lock, and does not enqueue until the release has merged.
- A tag on another commit than the release's merge commit gives the `warning:` line and skips the plugin update.
- docs/reference-merging.md § Merge queue says how a release goes through the queue, and the old refusal's text is gone.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
