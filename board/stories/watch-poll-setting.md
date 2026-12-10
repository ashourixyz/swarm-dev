---
kind: code
status: ready
fix: true
depends_on: []
touches: [bin/settings/, bin/lib/merge.sh:WATCH_POLL, docs/method.md:settings table, docs/reference-models.md:settings]
estimate_lines: 80
easy: true
---

# watch's poll interval is a setting, so a board with many conductors can stay inside GitHub's limit

A user on 0.42.0 with 54 conductors reported about 11,600 GitHub points an hour against a 5,000 limit, and no documented poll setting. On main watch polls every 60 s, hard-coded (bin/lib/merge.sh:18, used at :4410). The lead and conductor polls (SWARM_LEAD_POLL, bin/lib/lifecycle.sh:2993; SWARM_CONDUCTOR_POLL, bin/lib/agents.sh:2217) are environment-only, and none of the three is in bin/settings/ or docs/. unblock makes no gh call (bin/lib/board.sh:3234), so the cost is watch's.

Add a `watch_poll` setting (seconds, default 60) as a file in bin/settings/, read where WATCH_POLL is set, and document it with the GitHub cost per conductor so a lead can size it. The watch-repo-name-cache story cuts watch's repeat `gh repo view` calls separately.

**Done when:**
- `watch_poll = 180` in the config makes watch poll every 180 s, and the default stays 60.
- A bad value is refused with the setting's check, as other settings are.
- docs/ names the setting and the gh calls one watch poll makes.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.
