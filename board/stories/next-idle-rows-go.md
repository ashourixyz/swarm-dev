---
kind: code
status: blocked
epic: port-next
port: true
depends_on: [foundation-exit, port-release-gates]
needs: the epics this one waits on (foundation-exit, port-release-gates): this epic is planned ahead of them, so every story waits until they land
touches: [internal/touchesrows/idle.go, internal/touchesrows/idle_test.go, internal/touchesrows/idle_compare_test.go, internal/touchesrows/testdata/idle/, docs/port/tests.tsv:touchesrows idle_compare row]
estimate_lines: 280
easy: false
---

# Go that nothing runs yet: touches_rows.py's --idle mode, in internal/touchesrows

Needs nothing from a story: touches-rows-go merged as https://github.com/ashourixyz/swarm-dev/pull/1399, so the clash check's rows are the binary's _touches-rows on main, and the list-file rule (internal/listfile, https://github.com/ashourixyz/swarm-dev/pull/1383) is there too. Of bin/lib/touches_rows.py's __main__, only the --idle mode is left (:121-220, with GIT_WAIT); its library functions stay, since flow_model_fit.py:15 and flow_predictions.py:12 import them. Adds internal/touchesrows/idle.go: Idle, the --idle mode rule for rule: a blocked story whose depends_on story shares no touches part with it and is not in its needs; a ready story with no build past queue_minutes; status read state-first; one git read of the story branches per checkout with a ready story about to get a line, 5 s at most in all, through iface.Repo. AGENT_KINDS, queue_minutes and the backlog conductor's name are arguments. It reuses Front, Entries and Overlap on main. The Python mode stays until next-switch deletes it, so a comparison test runs both over the same boards (HLD exception 3). Go testdata records the Python's lines, and the comparison skips once the mode is gone, so the test outlives it.

From the plan PR's codex pass: Python's branched gives each checkout's git read GIT_WAIT seconds, and stops further reads only after an actual timeout; there is no 5-second total. Keep that per-checkout bound exactly. A tighter total budget would change which idle lines print, so it is not in this port.

**Done when:**
- (1) The Go test passes, each want as the Python gave it: a blocked story freed by a dependency in review, one held by a shared touches part, one whose dependency is in its needs, a ready story under and past queue_minutes, a story with a branch already pushed, and a git read cut at 5 s.
- (2) The comparison test passes, and skips when touches_rows.py has no --idle mode (shown on a worktree copy without .git).
- (3) On a worktree copy without .git, the Go test goes red when needs is ignored, and when the 5 s bound is per checkout. The PR quotes the FAIL lines.
- (4) go test ./..., the layer checks (internal/layers) and scripts/select-tests.sh --run pass.
