---
kind: code
status: ready
epic: v041-fixes-speed
fix: true
depends_on: []
touches: [cmd/swarm/cigate_test.go:TestCIGateQueueMain]
estimate_lines: 60
easy: false
---

# TestCIGateQueueMain's missing and past_the_seconds cases fail now and then in go-checks

On 2026-12-09 these subtests failed go-checks in the merge queue twice, on two PRs that do not touch ci_gate: https://github.com/ashourixyz/swarm-dev/pull/1633 (run 48197004647, job 147939302314, at 00:36) and https://github.com/ashourixyz/swarm-dev/pull/1653 (run 48247011571, job 148107876965). main passes it.

```
--- FAIL: TestCIGateQueueMain/past_the_seconds (5.30s)
    cigate_test.go:186: queue-main read release.yml's push runs 0 times; want 0 (0: more than one)
```

The message itself is wrong: it says 0 against a want of 0 and then "more than one", so the check reads its count once for the comparison and again for the message, or two parallel subtests share the stub's call log. https://github.com/ashourixyz/swarm-dev/pull/1620 already moved these parallel subtests' stubs under ForkLock for a different race (ETXTBSY). Find what the subtests share or read twice, make each subtest's count its own and read once, and make the failure message print the count it compared.

**Done when:**
- The cause is named in the PR with the evidence.
- `go test -run TestCIGateQueueMain -count=<N> ./cmd/swarm/` under load (at most 4 CPUs, -race if it shows the share) passes in enough runs to have shown the failure before the fix; the PR quotes both counts.
- The fix proved on a worktree copy without .git: with it removed, the loop fails again; the PR quotes the FAIL lines.
- gofmt, go vet and go test ./... (internal/layers included) pass.
