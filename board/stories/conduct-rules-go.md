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

Uses conduct-merge-rules-go's startable rule in internal/brief (conductMergeStartable, conduct_merge.go:133, which stacked_rule prints; the same package, so unexported is fine). auth_rule, goal_rule, give_up_rule, goal_rule_if_on, stacked_rule and clash_rule (bin/lib/build.sh:1580-1763) go in internal/brief/conduct_rules.go, text byte for byte in raw strings. stacked_rule and clash_rule print the binary's push line (`_stack-text push '<base>'`, :1707, :1746): the Go calls internal/stacktext's BaseMergePush (stacktext.go:21) in process. Settings (goal, escalate_after, escalate_ladder) and goal_rule's transcript path come in as arguments. No caller and no bash change: conduct-brief-go wires them into ConductBrief and deletes the six bash bodies, so no binary_run line lives for one wave only. risk high: auth_rule tells every conductor how its agents authenticate.


Re-read (2026-12-21, reread-port-conduct, main a77cdb52): two rules changed. clash_rule's clash sentence now says two parts clash when one starts with the other's words, past a leading §, #, "the", "a" or "an", with the `x.md:merge queue` and `x.md:merge base` example (bin/lib/build.sh:1736-1738), and its conflict nudge asks for the tests of the resolved files. stacked_rule's base-merge line and clash_rule's nudge carry the stacked push line from `_stack-text push '<base>'`, a binary call inside each rule.

**Done when:**
- (1) go test ./internal/brief/ has table-driven cases from the bash's recorded outputs for each branch: goal on and off, escalate_after 0 and 2, escalate_ladder set and empty, an epic and the backlog, and the PR names the command that recorded them. (2) On a worktree copy without .git, a case goes red with give_up_rule's escalate_after = 0 sentence dropped, with clash_rule's list-file sentence dropped and with auth_rule's first line changed; the PR quotes the FAIL lines. (3) gofmt, go vet, go test ./... and the layer checks pass.
- Go tests: stacked_rule's and clash_rule's text hold stacktext.BaseMergePush("<base>")'s line where the bash's recorded output has it, and clash_rule's part sentence as the bash prints it. On a worktree copy without .git one goes red with the push line left out of clash_rule; the PR quotes the FAIL line.
