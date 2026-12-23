---
kind: code
status: blocked
epic: port-frame
port: true
depends_on: [log-finding-port, review-rounds-go, stepped-up-since-go, tell-switch, close-agent-go, close-fields-go, bridge-starts, loop-exit]
needs: log-finding-port: internal/logfinding.Flags. review-rounds-go: internal/review.Round. stepped-up-since-go: internal/eventreads.SteppedUpSince. tell-switch: the Go tell kinds. close-agent-go: the Go close causes. close-fields-go: internal/agentnames.Cut. bridge-starts: frame.go's outcome line form.; the epics this one waits on (loop-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/cmdevent/cmdevent.go, internal/cmdevent/cmdevent_test.go, docs/port/swarm-names.tsv:SWARM_UPGRADE_WORKER row, scripts/test-map.tsv:internal/cmdevent row]
estimate_lines: 290
easy: false
---

# Go that nothing runs yet: which events.tsv line each command gets, as bash main decides it

Needs log-finding-port (internal/logfinding.Flags), review-rounds-go (internal/review.Round), stepped-up-since-go (internal/eventreads.SteppedUpSince), tell-switch (the Go tell kinds; is_tell_kind is left only for main), close-agent-go (the Go close causes), close-fields-go (internal/agentnames.Cut, bash's per-byte agent_name) and bridge-starts (frame.go's outcome line, the form a tell's queued: or replaced: End reads). New rules package internal/cmdevent, rule for rule from bash main (bin/swarm.sh:1514-1610 as loop-exit leaves it), reading through iface.Store and the clock. Logged(name, args, readOnly, environ): no for an empty name, a read-only entry (the caller says which), tidy without --yes, and an upgrade that is neither the worker (SWARM_UPGRADE_WORKER=1) nor --foreground. Start: the command and target per arm: agent's name through agentnames.Cut, log-finding(:declined|:filed|:stale) with the flags skipped, reconcile and unblock +, merge, intervene and hold !, tidy -, tell:<kind> and close:<cause> only for a real one, upgrade's epic, reset, drop and reset:held (held_for read through internal/frontmatter), dialog, review with --head, board-pr:<step>, story --strict, step-up:resume, review-agent:next with `ok (round <n>)` and round=, review-agent:recheck, a start's round=, else $2. End: none for !; on a failure the die line or `failed (exit N)`, target without +; none for a close a step-up took since the start, and none for restart; a tell's queued: or replaced: line, read as bridge-starts' outcome line has it; none for +; else the ok outcome. Interrupted: the command, the target without + or !, `interrupted`. A Go test has one case per arm and per End branch, each with bash main's command, target and outcome, from tests/events_test.sh's cases where it has them, plus an agent name with é and over AGENT_NAME_MAX bytes. Nothing runs it until frame-events-go.

**Done when:**
- (1) go test ./internal/cmdevent/ covers every arm and End branch listed, and the non-ASCII agent name gives bash's byte cut. Its stale case: `log-finding --stale <why> <kind> <pr> <text>` gives the command log-finding:stale and the target `<kind> <pr>`, the two flag words skipped. (2) On a worktree copy without .git, a case goes red with each of: reset:held not read, a tell kind not checked, the close step-up skip dropped, the die line's second line taken, the + target kept on a failure, the agent name cut per code point; the PR quotes the FAIL lines. (3) The layer checks, gofmt, go vet ./..., go test ./... and tests/port_swarm_names_test.sh pass.
