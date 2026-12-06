---
kind: code
status: blocked
epic: port-wait-agent
port: true
depends_on: [readers-exit]
needs: the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/waitagent/agent.go, internal/waitagent/agent_test.go]
estimate_lines: 300
easy: false
---

# Go that nothing runs yet: wait_agent, with its nudges, resumes, usage-limit waits and stall step-up

Needs nothing: settle, the rules, the resume (deliver-prompt-go's Deliver, once), the nudge (prompt-reads-go's Prompts once form), SendKeys with its bound, LoginExpired, ReadState, longest_child, the ladder step and the clock come in as funcs in a Deps of its own, which wait-agent-switch fills. internal/waitagent/agent.go, rule for rule (bin/lib/agents.sh wait_agent): `pushed <sha>` first; a stall's line with longest_child's after `; `, its incident with the story's slug and the three reads, then the ladder step with the reads (exit 0, STEP_UP_PARTWAY, STEP_UP_BUSY and its line, each with the longest-running line and its PID warning) or WAIT_STALLED; `stuck:` with WAIT_STUCK; a failed settle at the timeout logging wait-timeout with read_state's word unless busy or herdr:working, or the caller waits again, with activity=; the usage limit (the dialog answered once, a failed send tried again a pass later, one usage-limit event and stderr line, a slice at a time, `usage-limit` and 1 at the deadline); an expired login (`auth`, its stderr line and login incident) before any resume; a model error (ModelStuck, WAIT_STUCK); an API error resumed while fewer than API_RESUMES (3) resumes ran in a row, so three resumes are sent and the fourth stop in a row is `stuck: api error`, with the pane's sum kept, never for a builder with goal on, `stuck: api error` on a resume not taken up, and the count reset by an ordinary turn (bin/lib/agents.sh:2005-2013; tests/epic_wait_session_test.sh:254); an idle Claude builder nudged up to IDLE_NUDGES (3) with goal off, logged `nudge <name>`, a nudge herdr could not deliver ending it. Every stderr line as today. This file holds no package comment and prefixes its test doubles with agent.

**Done when:**
- (1) Go tests over fakes from the bash's recorded outputs: idle with a PR; three nudges then idle; a failed nudge; goal on (no nudge); three resumes, each delivered and logged with its `(n/3)` line, then a fourth API-error stop in a row returning WAIT_STUCK with no fourth delivery; an ordinary turn after two resumes, then three more resumes; a resume not taken up; goal on with an API error on a builder (stuck at once) and on a conductor (resumed); a model error idle and busy; an expired login behind an API error (auth); the usage dialog answered, a send that failed then worked, the waiting line, the deadline; a stall with the ladder off (3), stepped up (0), partway (1) and busy (0, its line); a timeout on blocked (logged), on busy (not), with the slice set (not). (2) On a worktree copy without .git, a test goes red with API_RESUMES at 2, with the resume count not reset by an ordinary turn, with the dialog answered twice, and with auth checked after the resume; the PR quotes the FAIL lines. (3) gofmt, go vet, go test ./... and the layer checks pass.
