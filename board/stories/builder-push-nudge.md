---
kind: code
status: ready
fix: true
touches: [bin/lib/lifecycle.sh:lead queue, docs/reference-lead.md:unpushed, tests/wait_lead_lines_test.sh:unpushed]
estimate_lines: 130
easy: false
---

# wait --lead flags a builder whose codex is clean but who has not pushed for a while

Twice on 2026-12-06 a builder sat over 20 minutes on a slow local test run after codex was clean, with nothing pushed, until the lead nudged it. The builder brief already says to push once its change's files pass. Filed for v0.39.0 on 2026-12-06, at the user's request.

wait --lead prints `unpushed: <slug> (codex clean <N> min ago, nothing pushed), exit: swarm.sh tell <slug> nudge <file>` once a builder's last codex round is clean and its branch has unpushed commits or changes for more than queue_minutes.

It lands in Go where the code it changes is ported or being ported (AGENTS.md's Go-first rule); a fix to bash not yet ported stays small and says which port story picks it up.

**Done when:**
- A stand-in builder with a clean codex round and unpushed work past queue_minutes gets the line; one that pushed does not. This is in tests/wait_lead_lines_test.sh.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
