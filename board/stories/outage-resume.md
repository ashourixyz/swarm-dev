---
kind: code
status: ready
depends_on: []
touches: [internal/leadqueue/outage.go, internal/leadqueue/outage_test.go, internal/herdrwait/outage_resume.go, internal/herdrwait/outage_resume_test.go]
estimate_lines: 150
easy: false
---

# After a network outage or a sleep, every agent stopped on it is resumed

After a 1-hour outage on 2026-12-08, four agents sat stopped on `API Error: Can't reach the API server (ENOTFOUND)` and two on 'Your computer went to sleep mid-response'; wait did not resume them, and `tell resume` queued the resume as busy for two of them. In Go: wait --lead resumes an agent whose last turn ended on a network error (ENOTFOUND, ECONNRESET, a timeout) as it does a sleep stop, once the network answers, and a resume tell goes at once to an agent whose turn ended on such an error.

**In Go (lead, 2026-12-09):** new logic lands in Go, as a binary entry under `cmd/swarm/` with its marker in `bin/ported/` and its rules in a package under `internal/`; the bash or Python it replaces keeps only the call. A fix to code the port has not reached yet may stay small and in place only when its PR names the port story or epic that picks it up, as AGENTS.md says.

**Touches (lead, 2026-12-09):** narrowed to the new files this story adds, so it builds beside the other stories in the same package. Put the new rules in those files; edit a shared file only for the one call that wires them in.

**Done when:**
- A test with a pane whose turn ended on the ENOTFOUND line gets one resume once the stub network answers, and none while it does not.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.
