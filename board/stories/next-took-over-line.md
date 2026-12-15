---
kind: code
status: blocked
epic: newest-lead
depends_on: [lead-file-rules, session-id-proof, next-no-wait-line]
needs: lead-file-rules: internal/leadfile's Read, Replay, TookFrom, PsColumns, StartOf, EnvSession and EnvPid; session-id-proof: its **You:** checks, which say where the session id and CLAUDE_PID come from and that CLAUDE_PID is the session's own process; next-no-wait-line (epic lead-loop): it edits cmd/swarm/next.go:nextCmd first
touches: [cmd/swarm/next.go:nextCmd - the took-over line after the front lines, cmd/swarm/next_took_over.go, cmd/swarm/next_took_over_test.go, tests/next_test.sh:took-over case, scripts/test-map.tsv:cmd/swarm/next_took_over row, commands/swarm.md:step 1 - the took-over: front line, docs/reference-lead.md:§ The lead - next's front lines' took-over: item, docs/running.md:§ Every stop - the took-over: row]
estimate_lines: 190
easy: false
---

# In the new lead's session, next names the old lead's pid while that same process runs

Needs lead-file-rules: Read, Replay, TookFrom, PsColumns, StartOf, EnvSession and EnvPid. Needs session-id-proof: the id's source, and check 4, that CLAUDE_PID is the session's own process. Needs next-no-wait-line (epic lead-loop): it edits cmd/swarm/next.go:nextCmd first. Epic Done when 4. After the front lines (w.front(), :649) and before the step, next prints `took-over: this session took the lead at <time> from the session with pid <pid>, which is still open; it ends itself at its next /swarm-dev:swarm`, for leadfile's TookFrom(this session's id). A pid alone is not identity, so it prints the line only when that pid is still the process recorded. First the store's Alive(pid) (internal/iface/iface.go:236-238). Then one Processes(PsColumns) read under a named bound: the row for exactly that pid must have the recorded start. A pid that is alive with another start is a reused pid, and gets no line. So do pid 0, a start of -, and a row whose pid and start are this session's own (the same process after a /clear that changed its id). A dead pid runs no ps. New wiring in cmd/swarm/next_took_over.go, called in nextCmd right after w.front(). It is not in nextFront, whose die drops every front line (cmd/swarm/next.go:670-672), nor in next.Front, so the drive's reads (cmd/swarm/drive.go) are untouched. A lead file that cannot be read, or a ps read that fails, gives no took-over line and one warning: line on stderr, and every other line prints as today. The id, the file and the start read come from internal/leadfile, which keeps this story under the 200-line cap for detection. commands/swarm.md step 1: after the front lines' list (:91-92), a sentence. On a took-over: line, tell the user the old session is still open and that ending it is theirs; run nothing for it. docs/reference-lead.md: its own item at the end of the front lines' list, before :148. docs/running.md § Every stop: a took-over: row after the 'a PR waiting for its review agent' row (:67).

**Done when:**
- cmd/swarm Go test with a fake store whose Alive answers per pid and a stub runner. sess-b leads after superseding sess-a, recorded with pid 4242 and start S. With 4242 alive and ps giving S, the took-over line comes right after the front lines and before the step, exactly. With 4242 alive and ps giving another start: no line. With 4242 not alive: no line and no ps run. Pid 0, or start -: no line. An old row whose pid and start are sess-b's own CLAUDE_PID and start: no line. sess-a and sess-c: no line.
- A lead file with a bad row, and a ps read that fails: no took-over line, one warning: line on stderr, and the front lines and the step print as they do with no lead file.
- tests/next_test.sh, end to end: sess-a's recorded pid is a sleep the test starts, with its real start, stopped by stop_test_group in its EXIT trap. sess-b's swarm.sh next prints the line naming that pid. Once the sleep is stopped, the line is gone.
- The test pins commands/swarm.md's took-over: sentence. tests/doc_check_test.sh passes.
- On a worktree copy without .git: with the start compare removed, the reused-pid case goes red; with the by-id check removed, the sess-c case goes red. The PR quotes the FAIL lines.
- tests/diff_run.sh --base <base> HEAD passes with no allow entry. The speed job passes: with no lead file it starts no process.
- gofmt -l . prints nothing; go vet ./..., errcheck ./..., go test ./... (internal/layers included) and scripts/select-tests.sh --run pass.
