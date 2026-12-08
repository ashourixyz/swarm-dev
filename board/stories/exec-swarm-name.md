---
kind: code
status: blocked
epic: port-wait-pr
port: true
depends_on: [wait-pr-frame-exit]
needs: wait-pr-frame-exit: EXEC_PORTED and binary_exec, which replace swarm.sh's process with the Go binary for a long-running ported command.
touches: [bin/lib/binary.sh:binary_exec, tests/binary_dispatch_test.sh:exec name]
estimate_lines: 80
easy: false
---

# A command swarm.sh execs into the binary still shows as swarm.sh and its command in ps

lw-switch (port-lead-wait) names this story in its depends_on: "swarm.sh's name in ps for the exec'd run". No story on the board had the slug (`swarm.sh tidy --board`, 2026-12-07), so lw-switch could never unblock.

Once wait-pr-frame-exit execs a long-running ported command (`wait`, `wait-pr`, `watch`) into the Go binary, ps shows the binary's path, not `swarm.sh <command>`. Readers that find a running wait by its command line in ps then miss it: resend_busy's check for a `swarm.sh wait` naming the agent (bin/lib/lifecycle.sh), and the lead's own checks that a `wait --lead` is running. Keep the exec'd process's command line naming swarm.sh and its arguments (for example `exec -a "swarm.sh" "${bin}" <entry> <args>`, so argv[0] reads as before), and say in the PR which readers were checked.

**Done when:**
- With a command in EXEC_PORTED, ps's command line for the running process starts `swarm.sh <command>` as it did in bash, in a tests/binary_dispatch_test.sh case.
- resend_busy finds a running exec'd `swarm.sh wait <agent>` as it finds the bash one, in a test.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
