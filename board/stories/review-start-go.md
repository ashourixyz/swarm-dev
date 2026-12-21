---
kind: code
status: blocked
epic: port-review-agent
port: true
depends_on: [start-agent-go, agent-field-go, free-name-go, trust-root-go, require-checks-go, base-port, sessions-go, session-sites-binary, start-unclear-go, start-retryable-go, tab-pane-go, story-frame-fields, story-port, readers-exit, port-story]
needs: start-agent-go: start.Start and its outer-retry argument. agent-field-go: agentnames.Field and NameClash. free-name-go: FreeName and ReadState. trust-root-go and require-checks-go: the trust and claude checks. base-port: the base. sessions-go: LoginExpired. session-sites-binary: session_took's log-only read. start-unclear-go and start-retryable-go: Unclear and Retryable. tab-pane-go: TabPane. story-frame-fields: STARTS_PER_REVIEW. story-port: its retry's nap.; the epics this one waits on (readers-exit, port-story): this epic is planned ahead of them, so every story waits until they land
touches: [internal/reviewagent/start.go, internal/reviewagent/start_test.go]
estimate_lines: 300
easy: false
---

# Go that nothing runs yet: review-agent's start, its tries and a start that failed

Needs start-agent-go's start.Start with the outer retry on; agent-field-go's agentnames (Field, NameClash); free-name-go's FreeName and ReadState; trust-root-go's and require-checks-go's checks; base-port's base; sessions-go's LoginExpired and session-sites-binary's session_took read; start-unclear-go's and start-retryable-go's internal/startretry (Unclear, Retryable); tab-pane-go's TabPane; story-frame-fields' STARTS_PER_REVIEW; and story-port's retry nap under SWARM_SLEEP_SCALE. Go that nothing runs: review-agent-go wires it, passing the round, the pass test, the brief, the worktree check and the pane closer as functions. internal/reviewagent/start.go: Start (review_agent, bin/lib/build.sh:229-304): SWARM_START_TRY read once and cleared from the agent's environment; the slug, URL, review-<slug> story, Done when, passed-head and still-reviewing refusals; the name clash before the state checks; the findings and stop files moved aside per try; the review-agent:try and retried review-agent lines; .head written last. StartFailed (review_start_failed and stop_back, :762-829): each state's outcome and text; the brief's first line read through iface.Store, not awk; the pane closed through the closer it is given (close alone, then pane-closed logged; false when the pane stays open), which review-agent-go fills with port-close's Go, internal/closepanes' ClosePane and PaneClosed (bash's close_pane and pane_closed are binary_run lines, bin/lib/lifecycle.sh:1012,1021); the put-back; and ` (try N of M)` only for a start that ran nothing. Agent names through report.AgentName. Go tests through fakes, each outcome's text and files against the bash's recorded runs.

**Done when:**
- (1) Go tests through fakes: a start on the first try; pane_not_found twice, then a start; three failures, the third dying with the command's line; an unclear start with the agent busy, idle with the brief in its log, idle with an expired login, unlisted and none; a pane the closer cannot close; a quick agent's findings file left in place; and SWARM_START_TRY at 2 and at 4. Each text, event line and file is as the bash's recorded run gives it. (2) On a worktree copy without .git they go red with the stop note not put back, the retry suffix kept after a pane left open, and the try count starting at 1 whatever SWARM_START_TRY says; the PR quotes the FAIL lines. (3) go test ./..., the layer checks and scripts/select-tests.sh --run pass.
