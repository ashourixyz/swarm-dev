---
kind: code
status: blocked
epic: newest-lead
depends_on: [lead-file-rules, session-id-proof, next-no-wait-line]
needs: lead-file-rules: internal/leadfile's Path, Read, Replay, Superseded, SupersededLine and EnvSession; session-id-proof: its **You:** checks, which say where the session id comes from; next-no-wait-line (epic lead-loop): it edits cmd/swarm/next.go:nextCmd first
touches: [cmd/swarm/next.go:nextCmd - the superseded check before newNextWire, cmd/swarm/next_lead.go, cmd/swarm/next_lead_test.go, tests/next_test.sh:superseded case, scripts/test-map.tsv:cmd/swarm/next_lead row, commands/swarm.md:step 1 - the superseded: line, docs/reference-lead.md:§ The lead - next's superseded: line paragraph, docs/running.md:§ Every stop - the superseded: row]
estimate_lines: 170
easy: false
---

# In a superseded session, next prints only the superseded: line

Needs lead-file-rules: Path, Read, Replay, Superseded, SupersededLine and EnvSession. Needs session-id-proof: the id's source. Needs next-no-wait-line (epic lead-loop): it edits cmd/swarm/next.go:nextCmd first. Epic Done when 1. In a session the lead file marks superseded, swarm.sh next prints only SupersededLine and exits 0: no front lines, no step, no conductor start and no no-wait: line. New wiring cmd/swarm/next_lead.go. nextCmd calls it after signalsIgnorePipe (:643) and before newNextWire (:644), so a superseded session reads nothing else. It stays out of _step: _step's cache key has no session (internal/next/step_cache.go:11-12), so its answer would reach the other session, and _step's output is unchanged. No id, no file, or a session not superseded: next is unchanged. A file that cannot be read gives one warning: line on stderr, and next goes on as today. next never writes the lead file. The id, the file and the line text all come from internal/leadfile, which keeps this story under the 200-line cap for detection. commands/swarm.md step 1: a sentence after 'then swarm.sh next.' (:83). A superseded: line in place of next's lines means another session took this board's lead: end this session's loop (ScheduleWakeup with stop, or CronDelete), start no agent and no wait --lead, run nothing else and end the turn. It says this in full, since swarm-runs-lead's paragraph may land after it. A session takes over mid-turn when another session's /swarm-dev:swarm runs while this one loops, so step 1 can meet the line. docs/reference-lead.md: a paragraph on next's superseded: line after the front lines section (:150). docs/running.md § Every stop: a superseded: row after the 'a lead story' row (:65), whose Do says to end that session, since it started nothing.

**Identity (re-scope, 2026-12-15, the user's go).** session-id-proof found that a /loop job outlives /clear and ticks under a new CLAUDE_CODE_SESSION_ID, while CLAUDE_PID is kept across /clear and changes on `claude --resume` (board/epics/newest-lead.md § Session id). So a session's identity is the pair (session id, CLAUDE_PID with its recorded start): a caller is the same lead as the current lead row when EITHER its session id equals the row's OR its CLAUDE_PID equals the row's pid and that process's start (one Processes(PsColumns) read, as lead-claim-cmd does) equals the row's recorded start. A pid of 0, a start of -, or a pid alive with another start never matches. A caller matching neither is a new session. next prints the superseded: line only when the caller matches the current lead row by neither half of the pair. The pid half is read only when the id is marked superseded, so a session that is not costs no ps read.

**Done when:**
- cmd/swarm Go test on a fixture board whose lead file has sess-a superseded by sess-b at a fixed time. next with CLAUDE_CODE_SESSION_ID=sess-a prints exactly the superseded line with that time and nothing else, and exits 0. With sess-b, with sess-c and with the id unset it prints byte for byte what it prints with no lead file. The lead file's bytes are unchanged after each run.
- In the sess-a case the herdr stub logs no call and no conductor start, and no-wait: does not print, even with the stale seen file that makes it print for sess-b.
- swarm.sh _step prints the same first line for sess-a and sess-b.
- A lead file with a bad row: next prints its usual lines, with one warning: line on stderr.
- tests/next_test.sh, end to end, in a fixture project whose lead file rows are written in the format internal/leadfile's package doc gives: sess-a's swarm.sh next prints the superseded line.
- The test pins commands/swarm.md's step 1 sentence: it names ScheduleWakeup's stop, CronDelete, no agent, no wait --lead and ending the turn.
- On a worktree copy without .git, with the call moved after w.front(), the nothing-else case goes red; the PR quotes the FAIL lines.
- tests/diff_run.sh --base <base> HEAD passes with no allow entry, since no fixture has a lead file. The speed job passes: with no lead file the check starts no process.
- gofmt -l . prints nothing; go vet ./..., errcheck ./..., go test ./... (internal/layers included) and scripts/select-tests.sh --run pass.
- The pair (a): sess-a is marked superseded by a rekeyed row of its own process (same CLAUDE_PID and start, new id sess-a2); next with id sess-a2 prints what it prints with no lead file.
- The pair (b): next with id sess-b (the lead) and another CLAUDE_PID prints what it prints with no lead file.
- The pair (c): next with id sess-a and a CLAUDE_PID that is not sess-b's (or is with another start) prints only the superseded line.
