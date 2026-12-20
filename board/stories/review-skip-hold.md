---
kind: code
status: ready
fix: true
loop: true
depends_on: []
touches: [bin/lib/build.sh:codex_loop_gate, tests/review_agent_test.sh:codex skipped hold case]
estimate_lines: 90
easy: true
---

# A risk: high story whose diff no reviewer read is held for the lead, not merged

board-pr-switch (#2553, risk: high, +916 -778) merged on 2026-12-20 with no reviewer having read its diff. Codex was at its usage limit, the fallback reviewer wrote no findings in its time, and the PR body said `codex skipped: usage limit`.
codex_loop_gate (bin/lib/build.sh) lets a `codex skipped: <why>` line pass the review agent's last gate, so under merge = agent the review agent merged it. The lead's own codex pass after the merge found nothing, but that was luck.

For a story with `risk: high`, a body whose only record of the loop is `codex skipped: <why>` (no clean codex run, no `reviewed by fallback <model>:` line) no longer passes. The review agent stops with `stopped: no reviewer read the diff of a risk: high story (codex skipped: <why>)`. That stop goes to the conductor and the lead as every stop does, and the merge waits until a reviewer has read the diff.
A story without `risk: high` passes as it does today, and the line is still passed on in the review and reply.
A `reviewed by fallback` line still passes, for any risk.

The review-brief port stories (review-brief-switch, review-shared-rules-go, review-brief-fixtures) are blocked behind this one in time. Their differential fixtures compare against the bash, so they carry this rule without any change of their own.

**Done when:**
- tests/review_agent_test.sh has a case where a risk: high story's brief stops on `codex skipped:` with the line above, and a case where a story without risk: high still passes it. Both fail with the change reverted, in a worktree copy without .git, and the PR quotes the FAIL lines.
- A `reviewed by fallback <model>:` line still passes for a risk: high story, held by a case.
- shellcheck and scripts/select-tests.sh --run pass.
