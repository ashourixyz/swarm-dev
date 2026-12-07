---
kind: code
status: blocked
epic: port-close
port: true
depends_on: [tell-arms, tell-switch, watch-arms, red-scan-switch, rate-backoff-entry, readers-exit, port-agent-starts]
needs: tell-arms: its `_record-incident` arm, which this extends with [slug], its `_api-stopped` and `_conduct-epic` arms, and the READ_ONLY_COMMANDS line; watch-arms: `_ladder-step` and its exits; tell-switch, red-scan-switch, rate-backoff-entry: they edit the same READ_ONLY_COMMANDS and RO_EXPECTED lines; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [bin/swarm.sh:bridge arms for close, bin/swarm.sh:_record-incident arm, bin/swarm.sh:READ_ONLY_COMMANDS, tests/events_test.sh:RO_EXPECTED, tests/close_arms_test.sh, docs/port/exit-codes.tsv:close arm rows, scripts/test-map.tsv:tests/close_arms_test.sh row]
estimate_lines: 230
easy: false
---

# The bash rules other epics own that close calls get one-call arms the Go can bridge

Needs tell-arms' `_record-incident`, `_api-stopped` and `_conduct-epic` arms, which this extends or reuses, and watch-arms' `_ladder-step` arm with STEP_UP_PARTWAY (4) and STEP_UP_BUSY (5) as its exits; tell-switch, red-scan-switch and rate-backoff-entry edit the same READ_ONLY_COMMANDS and RO_EXPECTED lines. Bash only; no output changes. These rules stay bash when port-close builds: their epics come after it. P3 keeps one copy: the Go runs each through bridge() on a call whose stdout is a buffer, since bridge() gives the child the call's stdout (cmd/swarm/bridge.go:31-40), so no new bridge form is needed. Each arm is one call of its function, printing and exiting as it does, with no logic of its own. A PR list is an argument, as JSON. The arms: `_impossible-story <slug> <listed> <prs>` (lifecycle.sh:1630); `_held-story <slug> <cause> <prs>` (:1644); `_escalate-story <slug> <attempt> <prs>` (:1606); `_review-state <file> <kept> <url>...` (board.sh:3568), printing REVIEW_HELD; `_review-pass <slug> <head>` (build.sh:1378); `_conductor-report <name>` (build.sh:2518); `_report-collected <name> <report> tried` (merge.sh:2021); `_fm-gone <item> <key>` (fm_gone, board.sh:4041, which reads a story a pull took off the board from git's copy; no story ports it, so close bridges it and adds no Go copy). tell-arms' `_record-incident <name> <outcome>` gains [slug], passed on as record_incident's third argument (agents.sh:1059), so a name of AGENT_NAME_MAX or more keeps its slug=. None is logged: each joins READ_ONLY_COMMANDS and RO_EXPECTED, as `_step-up` does. The lines a function writes (held, escalated) are its own record_event calls, as today. docs/port/exit-codes.tsv gains each arm's rows.

**Done when:**
- (1) New tests/close_arms_test.sh drives each arm through swarm.sh: an impossible block with listed 1 and 0; a hold for paused and for cleared-on-error; an escalated block for an escalate role, and nothing for another role; a review state to review, and to blocked with the parents printed; a review pass and none; a report and none; a close tried and not; fm_gone on a story on the board and on one a commit deleted; and an incident for a 33-character name with its slug, carrying slug=. Each exit and output is its function's, and events.tsv gets only the function's own lines. (2) Each case goes red on a worktree copy without .git with its arm's exit inverted or an argument dropped. The PR quotes the FAIL lines. (3) tests/events_test.sh and the docs/port list tests pass; shellcheck, make check and scripts/select-tests.sh --run pass.
