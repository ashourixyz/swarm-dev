---
kind: lead
status: ready
fix: true
depends_on: []
touches: [.github/workflows/macos.yml:macos-shard]
estimate_lines: 8
---

# A macOS run stops when the merge queue has dropped its group

When a PR leaves the merge queue, GitHub rebuilds the groups behind it. The old groups' macOS runs keep the account's few macOS runners busy, and the queue waits. On 2026-12-30 eleven PRs were queued, the oldest for 75 minutes.

**Scope:** the first step of `macos-shard` in a merge group reads whether the group's branch is still on GitHub, and stops the job when it is gone. Any other failure of the read lets the job go on.

**Done when:** the step exits 0 for a branch that is there, 1 for one that is gone and 0 when GitHub cannot be reached, and the workflow tests pass.
