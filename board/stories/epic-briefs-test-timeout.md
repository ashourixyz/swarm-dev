---
kind: code
status: ready
fix: true
epic: reliability
touches: [tests/epic_briefs_test.sh, tests/claude_stub.sh]
estimate_lines: 120
---

# Make tests/epic_briefs_test.sh finish well under its time cap

tests/epic_briefs_test.sh was reaped at its 1800 s cap (TEST_FILE_TIMEOUT for a SLOW file) 11 times on 2026-12-15, per .swarm/events.tsv's reap lines. No other test file was reaped as often, and each reap cost a builder half an hour. The file is 628 lines. It drives real `swarm.sh agent`, `story` and `conduct` starts against herdr and claude stubs and a local bare remote, one after another. It sets SWARM_PROMPT_TIMEOUT_MS=3000, so each start's prompt wait can take up to 3 s, and under the machine's load those waits stack up.

Find where the time goes: time each case under `make test TESTS=tests/epic_briefs_test.sh`, then once more with the load high. Fix the slow part: a wait the stubs could answer at once, starts the cases could share, or setup repeated per case. If the cases cannot get faster, split the file into two or three files of related cases, so each runs in parallel and none nears the cap. Keep every check.

**Done when:**
- The PR body gives the file's run time before and after on the same machine, and the after time is under a third of the cap.
- Every check the file had before still runs, in this file or in the split files, and passes.
