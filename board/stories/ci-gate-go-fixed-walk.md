---
kind: code
status: ready
port: true
epic: helpers-ci-gate-core
touches: [internal/merge/cigate.go:constants, internal/merge/cigate_test.go:constants]
estimate_lines: 40
easy: true
---

# Port ci_gate.py's FIXED_WALK constant to Go with the others

From the v0.33.0 retro (out-of-scope finding on https://github.com/redscaresu/swarm-dev/pull/1221). `FIXED_WALK = 20` (bin/lib/ci_gate.py:9) is the number of board-only commits the fixed-steps walk goes back over. It was not ported with the other ci_gate.py constants. Add it next to them in internal/merge, with the same value and comment, run by nothing yet.

**Done when:**
- internal/merge has the constant with value 20, and a Go test asserts it equals the value the Python reads (parsed from bin/lib/ci_gate.py), so the two cannot drift.
- The test fails when either value changes.
