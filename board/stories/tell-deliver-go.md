---
kind: code
status: blocked
epic: port-tell
port: true
depends_on: [deliver-prompt-go, readers-exit, port-agent-starts]
needs: deliver-prompt-go: prompt.Deliver and HERDR_BLOCKED_UNSENT.; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [internal/telldeliver/deliver.go, internal/telldeliver/deliver_test.go, scripts/test-map.tsv:internal/telldeliver row]
estimate_lines: 240
easy: false
---

# Go that nothing runs: tell's two-try delivery, and the idle report over a stale blocked

Needs deliver-prompt-go's prompt.Deliver and HERDR_BLOCKED_UNSENT. tells-files-go's PaneClear, report-agent-bound's ReportAgentWithin, the `_restart-session` and `_record-incident` arms (tell-arms) and tell-findings-go's RoundFields come in as funcs in its Deps, filled by tell-wire, so all build at once. New rules package internal/telldeliver. Deliver is tell_deliver (agents.sh:2883-2912). It makes two tries, and a success keeps Deliver's warnings on stderr. A failure that is not a swarm die passes through with its code. On the first try's HERDR_BLOCKED_UNSENT it runs Unblock. When Unblock reports, Deliver writes the stderr line and the `stale-blocked: ...` incident and tries once more. It keeps the findings texts for `the brief was not taken up: herdr sent it the brief` and `herdr sent it the brief`, with the round fields. A delivery from the queue goes to its own pane and no other. Unblock (:2845): the time in nanoseconds before the read, PaneClear, then HerdrIdle and its three clauses. HerdrIdle (:2864) takes the kind and session from the name's last 7-field agents.tsv line and reads the .argv under the resume dir. It gets the session id through RestartSession, then reports idle with --seq and the argv through the report func at TELL_HERDR_WAIT, failing with 1 or 2. Every text is word for word.

**Done when:**
- (1) Go tests through fakes, from tests/tell_blocked_test.sh's cases: a blocked refusal over a clear pane reports idle once and sends again; a prompt raised after the read keeps herdr's blocked, and the tell fails with the sent-again text; a codex agent gets no report; the report func is given TELL_HERDR_WAIT, and its cut fails with 2's clause; each findings text. (2) Each goes red on a worktree copy without .git with its rule broken: no second try, --seq taken after the read, a report sent for codex. The PR quotes the FAIL lines. (3) gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass; scripts/test-map.tsv maps internal/telldeliver.
