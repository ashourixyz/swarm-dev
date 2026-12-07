---
kind: code
status: blocked
epic: port-lead-queue-prs
port: true
depends_on: [next-idle-go, next-epic-reads-go, bg-running-binary, panes-records-go, foundation-exit, port-next]
needs: next-idle-go: next.PlanPROpen. next-epic-reads-go: boardstate.WorktreeFor. bg-running-binary: internal/bgtasks' bg_running. panes-records-go: internal/panes' herdrState.; the epics this one waits on (foundation-exit, port-next): this epic is planned ahead of them, so every story waits until they land
touches: [internal/prqueue/plans.go, internal/prqueue/plans_test.go, internal/prqueue/testdata/plans/]
estimate_lines: 300
easy: false
---

# Go that nothing runs yet: the planned:, plan-missing: and plan-stalled: lines

Needs next-idle-go (next.PlanPROpen), next-epic-reads-go (boardstate.WorktreeFor), bg-running-binary (internal/bgtasks) and panes-records-go (internal/panes' herdrState). plans.go, rule for rule from bin/lib/lifecycle.sh:3577-3738: the swarms (tab records scope-<epic> and plan-<hld>, overflow tabs, started dirs no record names), the agents (record lines and start marks newer than the reference, the -<epic> suffix, the split critic's worktree reference, base-rev or the HLD file by BOARD_IN_REPO), a fresh output counted only when it parses as Python's json.load does (internal/pyjson), plan-missing: past the start grace and absent, idle or done with no background task, plan-stalled: for a working agent quiet PLAN_STALL_MINUTES, no herdr list keeping LEAD_SEEN's lines, and planned: only with a listing record and no board PR worktree. Each agent's status comes through herdrState, the one place agent-state-go-check allows a read of agent_status, so internal/prqueue holds no agent_status literal. label_record is a func; the agent name is report.AgentName; the start grace is passed in, as its formula reads the agent starts' timings. Go testdata records the bash's outputs over tests/plan_lines_test.sh's and plan_names_test.sh's cases.

**Done when:**
- (1) Go tests: each line kind, an overflow tab, marks from an earlier attempt, an output older than its reference, an output that does not parse, NaN accepted as Python does, an idle agent with a background task, no herdr list, an HLD plan. (2) Each goes red on a worktree copy without .git with its rule broken; the PR quotes the FAIL lines. (3) gofmt -l . prints nothing; go vet ./... and go test ./... pass, the layer checks included; scripts/select-tests.sh --run passes.
