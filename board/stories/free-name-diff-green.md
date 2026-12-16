---
kind: code
status: ready
epic: port-agent-starts
fix: true
depends_on: []
touches: [scripts/allow/stage-3/free-name-go.md, tests/diff_allow.py:moved rule, tests/diff_allow_test.sh:moved cases]
estimate_lines: 120
easy: false
---

# Main's differential run is green again after free-name-go moved read_state onto the foreground

Main's differential run has been red since #2336 (free-name-go) merged as 4506838: run https://github.com/ashourixyz/swarm-dev/actions/runs/49884035870 failed twice, so it is no flake.
Its one difference is the fixture herdr_events_busy: tree a made its second `herdr agent list` inside a background step (calls:[bash <run>/meta/shims/herdr agent list]), and tree b makes the same call, in the same order, on calls:fg, since read_state now runs in Go on the foreground.
That is the read-moved-onto-the-foreground case that tests/diff_allow.py's --moved rule exists to pass, yet the run on main does not pass it.

Find which of the two is at fault, from the failing run's log and from tests/diff_run.sh run on main's tree, and fix that one:
- free-name-go's allow entry, scripts/allow/stage-3/free-name-go.md, lacks hunks for herdr_events_busy (when the run in question is a --base or tag run, where --moved is refused, an entry is the only way to pass the move); or
- --moved's rule in tests/diff_allow.py does not cover this move (for example a call before it on b's calls:fg that is off the read list, or a step label it does not match), in which case the rule is fixed and tests/diff_allow_test.sh gains a case for it.

Say in the PR which it was and why, quoting the run's DIFF lines.
Change no Go and no bash under bin/: read_state's move to the foreground is intended (free-name-go).
The differential is not a required check, but it must be green before the v0.48.2 patch.

**Done when:**
- (1) The same differential run that went red on main (the workflow's job and mode named in the PR) passes on this branch's tree, and the PR quotes its summary lines, including the moved: or allow line that now passes herdr_events_busy.
- (2) No other fixture's result changes: the PR quotes the run's counts against main's.
- (3) If tests/diff_allow.py changed, a new case in tests/diff_allow_test.sh fails with the fix removed, on a worktree copy without .git, and the PR quotes its FAIL line; an extra or a dropped call in that fixture still stays red.
- (4) scripts/select-tests.sh --run passes.
