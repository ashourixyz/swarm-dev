---
kind: code
status: ready
fix: true
touches: [scripts/test.sh:python cache, tests/test_runner_test.sh:pycache]
estimate_lines: 50
easy: true
---

# A test that copies the checkout no longer races another test's __pycache__ files

On 2026-12-06 the v0.38.0 release left the merge queue once: tests/binary_fetch_test.sh's cp of the checkout failed on bin/lib/__pycache__/touches_rows.cpython-314.pyc.<pid>, a temporary file another test's python3 was writing. Filed for v0.39.0 on 2026-12-06, at the user's request.

Set PYTHONDONTWRITEBYTECODE=1 for every test file make test runs, so no test writes into the checkout's __pycache__.

It lands in Go where the code it changes is ported or being ported (AGENTS.md's Go-first rule); a fix to bash not yet ported stays small and says which port story picks it up.

**Done when:**
- make test runs each file with PYTHONDONTWRITEBYTECODE=1, and no __pycache__ appears under bin/lib after a run. This is in tests/test_runner_test.sh.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
