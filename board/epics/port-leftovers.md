---
status: active
agreed: 2026-12-29
depends_on: []
---

# The tests and tools that only the port to Go needed are gone

**Problem.** The port ended with v0.50.0 (2026-12-29), and what proved it is still here and still run. Counted on main cb2cdbd1c:

- `scripts/allow/`: 215 files, 51,459 lines, each a difference agreed between an old release and a port story.
- `tests/diff_*`: 275 files, 35,383 lines, the comparison run of an old tree against a new one. It took about 33 minutes on v0.50.0's tag.
- Go tests named `*_compare_test.go` or `*_bash_test.go`: 13 files, 3,462 lines. Other Go tests may hold to recorded bash answers too.
- `docs/port/`: 8 files, 1,455 lines.
- All of `tests/*.sh`: 116,596 lines, up from 56,023 at v0.31.2, beside 929 Go test files. How much of it repeats a Go test is not known.
- `bin/binary.sh`, 880 lines, and `scripts/*.sh`, 2,408 lines, which nobody has looked at for what can go.

**It starts with a survey, read-only, in two stories side by side:** survey-bash-tests and survey-port-tools. For each bash test, comparison fixture and leftover tool, it says what it checks, which Go test already checks that (by file and test name), how long it takes in CI, and one of: delete, keep, or move to Go. A guess is marked as one. The user reads that list and agrees it before any story deletes anything.

**Done when:**
- The user's dated yes to the survey's list is on the board, and every file the list marks delete is gone from main.
- Every behaviour a deleted test was the only check of has a test that fails when it breaks. The PR that deletes the test shows that by breaking it.
- A PR's CI and a release's checks no longer compare against an old tree, or the list says which part stays and why.
- CI's wall time and the lines of bash, before and after, are recorded.

**Out of scope:**
- Any change to what a command does.
- `bin/swarm.sh`, the hooks and the gh shim, which stay as thin starters.

**Constraints:**
- A core of tests that run the real commands from outside stays. The survey names it.
- `swarm.sh merge` cannot merge a PR of over 300 files, so the large deletions are split.
- A required check is taken off GitHub's ruleset only with the user's yes, and before the job that reports it goes.
- `bin/binary.sh` keeps checking the digest and the attestation of what it downloads.

**Your part:** agree the survey's list, and say yes to any change to the required checks.

**Planned in two steps (2026-12-29):** the user asked for this plan and said yes to starting with the survey. Only the surveys and the user's reading of them (agree-leftovers-list) are planned now. The deletion stories are planned from the agreed list, since nobody can size them before it.

**The port tools' list is agreed (2026-12-29).** The lead put docs/port-leftovers/tools.tsv to the user as 399 files, about 71,000 lines, plus the few that only support them. The question was: "Do you agree to deleting these 399 leftover port files, plus the few that only support them, from swarm-dev in seven PRs, including the comparison run, with the speed run kept?" The user answered "yes". The user was told that nothing then compares one release with the next, and that a small lint check takes over from the no-Python tests. The bash tests' own list is not part of this yes: agree-leftovers-list asks for it.
