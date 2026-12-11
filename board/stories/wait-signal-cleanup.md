---
kind: code
status: ready
fix: true
touches: [bin/lib/lifecycle.sh:wait read-only path, tests/events_test.sh:wait signal]
estimate_lines: 80
easy: true
---

# A signal to swarm.sh wait ends the herdr wait it started too

Today a TERM or INT sent only to the bash pid while `herdr agent wait` hangs ends `swarm.sh wait` at once, but leaves its children running: the read-only wait path skips main_signal, which tell's path has. port-wait-agent's signal test (wait-agent-signals-test) pins that baseline, and the Go port keeps it, since a port changes no behaviour. Found by codex on the port-wait-agent plan (2026-12-06).

Make wait end its children on a signal, as tell does. `later` until the user starts it.

**Done when:**
- A TERM to the bash pid while a stand-in herdr wait hangs ends wait and leaves no child running. This is in tests/events_test.sh.
- The case fails when the cleanup is removed (proved on a worktree copy, as AGENTS.md says).
