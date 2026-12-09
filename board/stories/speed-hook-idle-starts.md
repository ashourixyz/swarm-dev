---
kind: code
status: later
depends_on: []
touches: [tests/diff_fixtures_hook_idle.sh, tests/speed_list.txt]
estimate_lines: 60
easy: false
---

# Check hook_idle's speed fixture can reach the base's process starts

Out-of-scope finding on https://github.com/ashourixyz/swarm-dev/pull/1586 (story-unsound): hook_idle's process starts cannot reach half the base's (hooks.json's sh -c, the hook's exec and the speed harness's 3-exec herdr call), so its speed row may compare unlike runs. Find whether the row measures what it names, and either fix the fixture or drop the row with the reason.

**Done when:**
- The PR states which starts each tree counts for hook_idle, and the row either compares like with like or is removed with the reason in tests/speed_list.txt's history.
- scripts/select-tests.sh --run passes.
