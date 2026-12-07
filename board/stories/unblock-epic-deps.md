---
kind: code
status: ready
fix: true
touches: [internal/board/unblock.go:epic deps, bin/lib/board.sh:unblock, tests/backlog_test.sh:epic deps]
estimate_lines: 150
easy: false
---

# unblock waits on a story's epic's dependencies as well as its own

unblock reads only a story's own depends_on. A story whose epic waits on another epic is readied as soon as its own dependencies land, even when the epic's are still open. In 14 port plans on 2026-12-06, codex found that gap again and again, and ci-gate-go-main was readied with nothing it could build. Filed for v0.39.0 on 2026-12-06, at the user's request.

A story is ready only when its own depends_on and its epic's depends_on (epics and stories, as unblock already reads them) are all done.

It lands in Go where the code it changes is ported or being ported (AGENTS.md's Go-first rule); a fix to bash not yet ported stays small and says which port story picks it up.

**Done when:**
- A story whose own dependencies merged but whose epic waits on an open epic stays blocked; once that epic is done it is readied. This is in tests/backlog_test.sh.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
