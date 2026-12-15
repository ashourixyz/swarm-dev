---
kind: code
status: blocked
epic: port-conduct
risk: high
port: true
depends_on: [conduct-merge-rules-go, readers-exit, port-story, port-merge]
needs: conduct-merge-rules-go: StartableRule in internal/brief.; the epics this one waits on (readers-exit, port-story): this epic is planned ahead of them, so every story waits until they land
touches: [internal/brief/conduct_rules.go, internal/brief/conduct_rules_test.go, internal/brief/testdata/conduct_rules/]
estimate_lines: 220
easy: false
---

# Go that nothing runs yet: the conductor's auth, goal, give-up, stacked and clash rules

Uses conduct-merge-rules-go's StartableRule in internal/brief (which stacked_rule prints). auth_rule, goal_rule, give_up_rule, goal_rule_if_on, stacked_rule and clash_rule (bin/lib/build.sh:2210-2388) go in internal/brief/conduct_rules.go, text byte for byte in raw strings. Settings (goal, escalate_after, escalate_ladder) and goal_rule's transcript path come in as arguments. No caller and no bash change: conduct-brief-go wires them into ConductBrief and deletes the six bash bodies, so no binary_run line lives for one wave only. risk high: auth_rule tells every conductor how its agents authenticate.

**Done when:**
- (1) go test ./internal/brief/ has table-driven cases from the bash's recorded outputs for each branch: goal on and off, escalate_after 0 and 2, escalate_ladder set and empty, an epic and the backlog, and the PR names the command that recorded them. (2) On a worktree copy without .git, a case goes red with give_up_rule's escalate_after = 0 sentence dropped, with clash_rule's list-file sentence dropped and with auth_rule's first line changed; the PR quotes the FAIL lines. (3) gofmt, go vet, go test ./... and the layer checks pass.
