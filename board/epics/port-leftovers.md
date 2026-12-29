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

**The bash tests' list is agreed (2026-12-29).** Of 319 bash tests, none can go as it is; 197 can move to Go and 122 stay (docs/port-leftovers/bash-tests.tsv, with read-1.tsv to read-4.tsv winning over it). The lead proposed the 50 slowest of the 197, about half of the bash tests' CI time and 17,000 lines. The question was: "Do you agree to moving the 50 slowest bash tests in swarm-dev to Go, deleting each bash version once its Go test is proven, and keeping the other 269 for now?" The user answered "yes". The other 147 move only when a story changes their code anyway, and no story here is for them.

**Moving a bash test to Go** (the move-*-tests stories). The test's row in read-1.tsv to read-4.tsv, or bash-tests.tsv, names the Go tests that cover its rule already and the cases only bash checks, most of them the call that wires the rule into cmd/swarm.
- List the bash test's cases. For each, name the Go test that fails for the same break, or write one. Put new tests in the story's own cmd/swarm/moved_*_test.go, so the stories do not clash, and use the stubs and helpers cmd/swarm's tests have. A case that needs a real child process may start one from Go.
- Drive the command's real entry, not a copy of its rule. Use short bounds in place of the bash test's naps where the code lets a test set them. Change no shipped code to make a test easier; if a case cannot be tested without that, keep that bash test, say so in the PR, and tell the conductor.
- Then delete the bash test, and mend what names it: scripts/test-map.tsv, scripts/test.sh, docs and comments. A map row that loses its last test gets one that still covers its files.
- swarm.sh merge matches a changed tests/ file against `touches` exactly. For one that is not listed, tell the conductor, who adds it in a board PR beside the build.
- Done when, for each bash test: the PR has a table of its cases with the Go test for each; for each case only bash checked, the PR shows the break, the bash test failing and the Go test failing; the Go tests pass 20 of 20 with `-race`; and the PR gives the bash test's seconds and the new Go tests' seconds. The Go tests take less than a quarter of the time, or the PR says why not.
