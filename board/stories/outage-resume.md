---
kind: code
status: later
depends_on: []
touches: [internal/leadqueue/, internal/herdrwait/]
estimate_lines: 150
easy: false
---

# After a network outage or a sleep, every agent stopped on it is resumed

After a 1-hour outage on 2026-12-08, four agents sat stopped on `API Error: Can't reach the API server (ENOTFOUND)` and two on 'Your computer went to sleep mid-response'; wait did not resume them, and `tell resume` queued the resume as busy for two of them. In Go: wait --lead resumes an agent whose last turn ended on a network error (ENOTFOUND, ECONNRESET, a timeout) as it does a sleep stop, once the network answers, and a resume tell goes at once to an agent whose turn ended on such an error.

**Done when:**
- A test with a pane whose turn ended on the ENOTFOUND line gets one resume once the stub network answers, and none while it does not.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.
