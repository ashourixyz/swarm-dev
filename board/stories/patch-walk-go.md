---
kind: code
status: blocked
epic: port-release-gates
port: true
depends_on: [patch-rules-go, port-board-readers]
needs: patch-rules-go: Deps, Reads, NonFixRule, gitBound and the per-change judge this walk calls; the epics this one waits on (port-board-readers): this epic is planned ahead of them, so every story waits until they land
touches: [internal/release/nonfix.go, internal/release/nonfix_test.go, internal/release/testdata/nonfix.json]
estimate_lines: 350
easy: false
---

# Go that nothing runs yet: non_fix_change's walk, its bounded gh read and its cache rule

Needs patch-rules-go: Deps, Reads, NonFixRule, gitBound and the per-change judge. Ports non_fix_change (bin/lib/board.sh:1631-1746) around the judge: the refusals for a board outside the repo, a bad <owner>/<repo>, an unreadable ref and a ref starting -, each line as today; the cache get and put through Reads.NonFixGet and NonFixPut under NonFixRule, the board rel and both SHAs, put only when keep holds; the two first-parent rev-lists (--full-history, the excludes); the day before <from>'s commit date in UTC (time.Unix, no time.Now), as perl's gmtime gives it; one `gh pr list --repo <r> --state merged --search merged:>=<day> --json number,headRefName,mergeCommit,author --limit 1000` through iface.CodeHost under a context made in this function that ends at the report's deadline, else after SWARM_NON_FIX_WAIT seconds (60; an invalid value is 60); a deadline already past cuts at once and starts no gh, as within does under a millisecond before it; the cut-at-the-deadline, no-answer-within and failed lines; the JSON read as the Python checks it (a 40 or 64 hex oid, an int number, a head and login with no blank or control byte; a row that does not read is left out); the rows (base, parent, PR), and the no-PR, shallow-edge and base-not-known lines with their no-cache rule. It returns the lines, or the why of a failure. The Go test carries every check of tests/non_fix_test.sh that patch-rules-go's test does not, on the same fixture built in Go with fixed commit dates and identity (a fake iface.CodeHost that returns the recorded list), wants recorded from the bash into internal/release/testdata/nonfix.json, so it outlives the bash. A fake CodeHost that sleeps until its context ends (capped at 30 s, so a missing deadline fails the case rather than hangs) checks the cut: a report deadline 1 s ahead, SWARM_NON_FIX_WAIT=1 with no report, and a deadline already past; each checks the elapsed time, the exact line, and that NonFixPut was not called. A cache file's name equals the name the bash writes (rule3-...), so an old session's bash and the Go read each other's answers.

**Done when:**
- `go test ./internal/release/` passes, each want as the bash gave it, the call-shape checks (one gh call, its day, no git log, one rev-list of changes) and the three cut cases among them. On a worktree copy without .git each break fails a case, quoted in the PR: a no-PR answer cached; the day read in local time; a cut gh read as an empty list; gh run under context.Background (the sleeping fake then runs to its cap and the elapsed-time check fails). `go test ./internal/layers/` passes, its deadline check among them.
