---
kind: code
status: blocked
epic: v041-fixes-speed
port: true
depends_on: []
needs: the epics this one waits on (): this epic is planned ahead of them, so every story waits until they land
touches: [internal/agentnames/cut.go, internal/agentnames/cut_test.go, scripts/test-map.tsv:internal/agentnames row]
estimate_lines: 80
easy: false
---

# Go that nothing runs yet: agent_name's per-byte cut, in internal/agentnames

Taken out of close-fields-go (port-close), which then reuses it: that story's internal/agentnames/cut.go part, so lead-stop-go can cut names now without waiting on port-close. New file internal/agentnames/cut.go: Cut(name, max) is bash's agent_name (bin/swarm.sh:707-712) and the lead-stop hook's name() (hooks/lead-stop.sh:114-119), per byte: ASCII upper case lowered, each byte outside [a-z0-9_-] one dash, an s first when the name does not start with a letter, cut at max bytes. It is not report.AgentName, which works per code point (internal/report/text.go:267-270). max is a parameter: frame-report-fields' AGENT_NAME_MAX accessor is not on main yet, and lead-stop-go passes the hook's 32. No behaviour changes.

**Done when:**
- (1) go test ./internal/agentnames/ passes with cases recorded from bash's agent_name: a plain slug, a 32-character name whole and one cut, an upper-case letter, a name with é (each byte a dash), a name starting with a digit (s first). (2) On a worktree copy without .git, Cut made per code point goes red; the PR quotes the FAIL line. (3) go test -v ./internal/layers/ passes.
