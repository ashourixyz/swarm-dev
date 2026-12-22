---
kind: code
status: ready
fix: true
depends_on: []
touches: [tests/upgrade_reads_test.sh:closed check processes case]
estimate_lines: 80
easy: true
---

# upgrade's closed check starts the same processes however many agents there are, on a loaded runner too

tests/upgrade_reads_test.sh:152 ("the closed check's processes do not grow with the agents") fails at random under load.
It failed main's CI at f731a2c (run 50931624778, test-shard (9)) on 2026-12-22, a commit that only deletes a board file. It also dropped #2626 from the merge queue on 2026-12-21. Both times the result was `no: 7 with 1 more agent, 34 with 9 more`: about three more processes for each added agent, where the check allows fewer than 8 in all. On its other runs the test passes.

The case runs `upgrade` twice, with 1 and then 9 more agents. It counts the `proc` lines the shims log between `claude 1` and the next `agent list` line (tests/upgrade_reads_test.sh:127-149). So either the closed check really does start a process for each agent on some path that only a slow run takes, for example a retry or a timeout fallback, or the window the awk takes is wrong when a slow run writes its lines in another order.

Find which, with the log of a failing run: make it fail locally under load (JOBS high, or a busy loop beside it), and read which programs the extra `proc` lines name.
- If upgrade reads per agent on a slow path, fix that path so it reads once a round, as the fast path does. This is the swarm's own loop (upgrade), so name the port story that picks up this bash.
- If the count's window is wrong, fix the test so it counts the closed check's processes alone.

Do not just widen the margin.

**Done when:**
- The PR names the cause, with the extra `proc` lines of a failing run quoted.
- A case that fails without the fix and passes with it. The PR quotes the FAIL line with the fix reverted, from a worktree copy without .git.
- tests/upgrade_reads_test.sh passes 20 times in a row locally under load (say at what load), and the PR quotes the count.
- shellcheck and scripts/select-tests.sh --run pass.
