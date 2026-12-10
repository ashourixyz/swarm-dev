---
kind: code
status: ready
fix: true
depends_on: []
touches: [bin/lib/merge.sh:dropped_hold, bin/lib/merge.sh:origin_repo, bin/gh-shim/gh]
estimate_lines: 60
easy: true
---

# merge reads gh's answer apart from its stderr, and the gh shim drops the agent variables

A user on 0.42.0 reported that the review agent's `swarm.sh merge` runs gh with CLAUDECODE, CLAUDE_CODE_ENTRYPOINT and AI_AGENT set, gh then prints hints, and merge holds on "dropped base lines unchecked". On main, dropped_hold reads the commit list with `2>&1` (bin/lib/merge.sh:1482), so any extra line fails the sha check at :1486, which ends in that hold (:1525-1526). merge.sh:1298 and origin_repo (:530) also read gh with `2>&1`. Neither merge nor bin/gh-shim/gh unsets the three variables. Whether gh prints hints under them is not verified here; the stderr mix is a bug either way.

Read gh's stdout alone at those sites, keeping stderr for the failure message, and have the gh shim unset CLAUDECODE, CLAUDE_CODE_ENTRYPOINT and AI_AGENT before it runs the real gh.

**Done when:**
- With a gh stub that prints a hint line on stderr beside a good commit list, dropped_hold passes.
- The shim runs the real gh with none of the three variables set.
- A gh failure still names gh's error in the merge refusal.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.
