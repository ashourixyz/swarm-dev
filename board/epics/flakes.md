---
status: active
hld: 2026-12-13-swarm-dev-v0-48-port-by-velocity-operator-merges
depends_on: []
---

# Fix the six flaky tests the HLD names

## Goal

HLD goal 24. For each of the six flakes the HLD names, the cause is found and fixed in its own test.

## Done when

**Done when:**
- For each of fx_swarms_cut's STUCK check, tests/diff_run_test.sh, tests/watch_cache_test.sh, tests/upgrade_detached_test.sh, tests/watch_opened_test.sh and TestPollLoopStaysQuiet, the PR names the cause, shows the test going red with the fix removed, and links repeat runs green on CI.

## Out of scope

- A quarantine system for flaky tests.
- Rewriting a test for its port: the port story does that.

## Constraints

- Repeat runs and load go on CI, never this machine (rules.md:31). Each test is proved able to fail (rules.md:25). CI gains no LLM cost (rules.md:29).
- Port stories rewrite three of the files: tests/watch_cache_test.sh and tests/watch_opened_test.sh (port-wait-pr), tests/upgrade_detached_test.sh (port-upgrade). Fix each before its port reaches it, or fold it into that port story at the re-read.
- tests/diff_run.sh and tests/diff_run_test.sh are also changed by stages-and-releases. The stories need a depends_on.
- shared-pr-read later rewrites what tests/watch_cache_test.sh claims.
- It carries no `stage:`, so a flake whose cause is slow to find does not hold v0.48.0. A change only under tests/ passes the patch gate in this repo (internal/release/nonfix_rules.go:91).
- A story that does not find its cause stops with what it tried, and the lead takes that to the user.

**Areas:** tests, internal/adapter/herdr, scripts/test-map.tsv

**Your part:**

- You: nothing, unless a flake's cause is not found. The lead then brings you what was tried, and you say whether to go on.
