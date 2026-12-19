---
kind: code
status: ready
fix: true
loop: true
depends_on: []
touches: [tests/next_agents_test.sh:tell refuses its own agent with no session, cmd/swarm/tell.go:refusal path, cmd/swarm/tell_check.go]
estimate_lines: 40
easy: false
---

# tell's refusal of an agent with no session sends no prompt, on every run

Since #2424 moved `swarm.sh tell` and its queued-tell check to Go, the case "tell refuses its own agent with no session and no herdr status as unknown" in tests/next_agents_test.sh has gone red at least twice: on main at 0b8eb61, and on #2474 (close-tests-outside, at 0e1c605). A rerun of the failed jobs passed on the same head both times.

In the red runs the refusal message was right, but the case still logged a prompt to the agent. close-tests-outside's builder thinks, without proof, that a queued tell's background check (cmd/swarm/tell_check.go) delivered it after `tell` refused: a race between the refusal and a check started earlier in the same case or a prior one.

Find which path sends the prompt and make the refusal final. Either `tell` starts or leaves no check for a refused tell, or the check re-reads the refusal and sends nothing. The fix is in tell's Go, under AGENTS.md's exception for a bug that breaks the swarm's own loop.

**Done when:**
- The case passes 30 runs in a row on this machine, one after another inside the test cap, and the PR quotes the count. It also passes in CI.
- With the fix reverted in a worktree copy without .git, a test that holds the background check until after the refusal goes red, logging a prompt, and the PR quotes the FAIL line.
- gofmt -l . prints nothing; go vet ./..., go test ./..., shellcheck and scripts/select-tests.sh --run pass.
