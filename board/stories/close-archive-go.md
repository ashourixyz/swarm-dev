---
kind: code
status: blocked
epic: port-close
port: true
depends_on: [sessions-go, store-start-methods, readers-exit, port-agent-starts]
needs: sessions-go: SessionID; store-start-methods: MakePrivateDir and WritePrivate; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [internal/sessionarchive/archive.go, internal/sessionarchive/archive_test.go, cmd/swarm/session_log.go:log finder, scripts/test-map.tsv:internal/sessionarchive row]
estimate_lines: 160
easy: false
---

# Go that nothing runs yet: archive_session

Needs sessions-go's SessionID and store-start-methods' MakePrivateDir and WritePrivate. close-fields-go's Cut comes in as a func. New rules package internal/sessionarchive. Archive is archive_session (lifecycle.sh:594-613): a name the cut changes is skipped; the session from agents.tsv's newest 7-field line (SessionID); a session with a copy already there (any <date>-*-<session>.jsonl.gz) is skipped; the log found by the rule behind `_session-log` (cmd/swarm/session_log.go), called in-process with no second copy; the folder made private; the log gzipped with compress/gzip into a private temp file, then renamed to <date>-<name>-<session>.jsonl.gz, the date local through internal/clock; on a failure the temp file goes and the stderr line names the log. It never fails its caller. If the log finder's rule sits in cmd/swarm, this story moves it to a rules package and session_log.go calls it there.

Re-read (2026-12-18, reread-port-close, main 158a6edc): archive_session is unchanged; only its lines moved. close-fields-go's Cut is internal/agentnames' Cut, on main already.

**Done when:**
- (1) go test ./internal/sessionarchive/ passes: a copy made at mode 0600 in a 0700 folder whose gunzip equals the log; a second archive of the session skipped; a cut name, a codex agent with no session (-) and a missing log skipped; a write that fails leaves no temp file, prints the line and returns no error. (2) On a worktree copy without .git, the existing-copy check dropped, and the mode left to the umask, each go red; the PR quotes the FAIL lines. (3) gofmt, go vet and go test ./internal/layers/ pass.
