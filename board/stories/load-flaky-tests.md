---
kind: code
status: ready
port: true
depends_on: []
touches: [internal/merge/prfetch_test.go:TestPRFetchPastItsWait, cmd/swarm/lead_bases_test.go:TestLeadBasesHungGhGroup, cmd/swarm/lead_wait_test.go:TestLeadWaitHeadsMemoryHeldForTheRun, cmd/swarm/refs_test.go:TestRefsWaitBoundsEachRead, cmd/swarm/tell_test.go:TestTellHerdrWaitCutsTheNote, tests/board_only_test.sh:case d]
estimate_lines: 80
easy: true
---

# Tests-only: six tests pass on a busy machine

Needs nothing. Builders of bash-retired's PRs saw these fail now and then under load, on code their PRs did not change (retro v0.50.0). Reproduce each first, with at most 4 load loops and only for the timed run. Fix each cause: wait on the event, or give a stub more time where the bound is not what the test checks. Loosen no bound a test exists to check, and add no retry.

**Done when:**
- The PR quotes each failure reproduced on the base, or says after 40 loaded runs that it did not fail, and leaves that test alone.
- Each changed test passes 40 of 40 under the same load, and the Go ones pass with `-race`.
- No file but tests changes, besides this story's own file.
