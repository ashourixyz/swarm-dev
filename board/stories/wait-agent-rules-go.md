---
kind: code
status: blocked
epic: port-wait-agent
port: true
depends_on: [close-fields-go, stall-binary, frame-report-fields, readers-exit]
needs: close-fields-go: agentnames.Cut. stall-binary: story_for. frame-report-fields: AGENTS_LOG, EVENTS_LOG and the backlog conductor's name.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/waitagent/rules.go, internal/waitagent/rules_test.go, internal/waitagent/testdata/rules/]
estimate_lines: 240
easy: false
---

# Go that nothing runs yet: nudge_reason, login_incident, usage_event and model_stuck

Uses close-fields-go's agentnames.Cut (login_incident's an()), stall-binary's story_for, internal/eventsoutcome (on main), and frame-report-fields' AGENTS_LOG, EVENTS_LOG and the backlog conductor's name. internal/waitagent/rules.go, rule for rule: NudgeReason (a ready code, docs or chore story with no open or merged PR on story/<slug>, through the story's repo origin and `gh pr list --state all` under the bound it is given, wait-agent-call-bounds' WAIT_GH_SECONDS; a gh or git failure counts as a PR; the reason line), LoginIncident (the episode rule: a login incident is open until an ok tell of findings, nudge, resume or the bare kind, a start of the name, or a conduct or review-agent start whose name cuts to it, the backlog's through its name; api-error, model-error, auto-denied, stalled, sign-blocked and sign-clear incidents passed over; otherwise `login: Login expired` is logged), UsageEvent (one usage-limit line unless the name's newest line is one) and ModelStuck (cut at MODEL_ERROR_CHARS, 200, per byte as bash's ${1:0:200} cuts). The repo dir comes in as a func (base-port's RepoDir). Move events_tail_agents_test.sh's login_incident cases (LOGINS_SH, :78-96) into Go tests over the same rows, plain and with a key=value tail on every row; wait-agent-switch deletes the bash block. This file holds no package comment and prefixes its test doubles with rules.

**Done when:**
- (1) Go tests from the bash's recorded outputs: NudgeReason for a ready code story with no PR, one with a closed PR only, an open one, a merged one, a story in review, a conductor, a gh failure; LoginIncident over the events_tail rows (open, kept across an api-error, ended by an ok tell:findings, a review-agent start, a long slug's resume), plain and tailed alike; UsageEvent twice; ModelStuck on a 300-character line. (2) On a worktree copy without .git, a test goes red with a closed PR counted, with a tell:note ending an episode, and with the backlog conductor cut as conduct-<epic>; the PR quotes the FAIL lines. (3) gofmt, go vet, go test ./... and the layer checks pass.
