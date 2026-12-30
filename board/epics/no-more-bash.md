---
status: split
depends_on: []
agreed: 2026-12-30
---

# swarm-dev is Go: its tests and tools too, so there is one language to manage

## Problem

The product was ported to Go by v0.50.0, but the repo is still about a third bash. On 2026-12-30 that was 92,276 lines:

- about 61,000 in 266 `tests/*_test.sh` files, which run the finished program from outside
- about 24,000 in `tests/diff_fixtures_*.sh`, much of it unused (delete-unused-fixtures deletes that part)
- about 4,000 in other test helpers
- about 1,900 in `scripts/`, 1,100 in `bin/` and 300 in `hooks/`

Two languages mean two test runners, two linters, a map from code to bash tests (`scripts/test-map.tsv`, 214 KB) and two sets of rules for a builder to know. The user asked on 2026-12-30 for the rest of the bash to go, because it will be simpler to manage. This replaces the 2026-12-29 agreement to keep these tests.

## Goals

**Done when:**
1. No `tests/*_test.sh` file is left. Each one's cases run as Go tests, or its PR shows, case by case, which existing Go test already checks the same thing, or that the case checks nothing that still exists.
2. Deleting comes first: a case a Go test already catches is not written again. For each moved case, its PR shows a break in the product that the bash test caught and the Go test catches too.
3. The speed run is deleted, with its workflow, its fixtures and what only it called. The user chose this on 2026-12-30.
4. `scripts/` holds no bash but what must run with no binary, and each file in `hooks/` is a few lines that find the binary and run it. What the test runner, test selection and test map did is done by `go test` and Go tools, or is gone because nothing needs it.
5. `bin/` keeps at most the small starter that finds or downloads the binary and runs it, since something must run before the binary is there. The plan gives its size and why each part cannot be Go.
6. Full CI on a PR takes no longer at the median than the 10.3 min of 2026-12-30, and the merge queue no longer than 12.4 min. No Go package's tests run past 5 min in one CI job.
7. AGENTS.md, the docs and the builders' briefs name no bash test, runner or map.

Split on 2026-12-30 into child epics: bash-tests-delete, bash-tests-merge, bash-tests-reports, bash-tests-lead, bash-tests-builds, go-starter-tests, ci-scripts-to-go, speed-run-out and bash-tools-out, which comes last.
The survey read all 267 files: 62 can go whole, 151 mostly, and 54 have to move. About 43,000 of 61,000 lines need no Go in their place.

## Non-goals

- No change to what swarm-dev does. A bug a move turns up is filed on its own.
- No rewrite of Go tests that exist, beyond taking in a moved case.
- The bash that a project using swarm-dev writes for itself, and the short `run:` lines of the workflows, stay.

## Constraints

- A bash test is deleted only in the PR that puts its Go test in place, never before.
- Moved tests do not all go into `cmd/swarm`: on 2026-12-30 that package passed 10 min on macOS and turned main red. Prefer a test of the package that holds the rule, and start the whole program only where the case is about the whole program.
- A stub program a test writes is written under ForkLock (#3153).
- macOS cover: every pull request cannot run macOS, so the plan says which moved tests run there and when. The bash 3.2 subset goes once the starter alone needs it.
- A required check's name stays, or its change is a step of the user's: rulesets are the user's.
- `swarm.sh merge` refuses a PR over 300 files. A story moves about 1,500 bash lines at most, so its review can be real.
- Running sessions on an older version still call the bash wrapper and hooks by path. The plan says how those paths keep working through an upgrade.
- Start after split-go-checks, and take no file that delete-unused-fixtures, delete-bash-recorders or the delete-dead-go stories hold until they merge.

**Your part:** agree the list of tests to delete. A yes for any change to the required checks, if the plan needs one.
