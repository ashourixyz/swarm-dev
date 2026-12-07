---
kind: code
status: ready
fix: true
depends_on: []
touches: [internal/frontmatter/bash_compare_test.go:runHarness, internal/frontmatter/testdata/harness.sh]
estimate_lines: 60
easy: false
---

# TestBashCompare stops its bash harness at its own deadline on macOS, and finds why the harness runs over

On 2026-12-07, macos-tests' TestBashCompare (internal/frontmatter) hit go test's 10-minute limit on 3 of 8 macOS runs: the v0.39.0 release's first merge group (run 47780848246) and both runs on main at 786f8be (run 47789575909), while the same commits passed in other runs. A red main froze every merge until a rerun passed. Linux has not hung.

runHarness gives the bash run a context that ends before the test's deadline (bash_compare_test.go:460-466), yet go test's own timeout fired first. So either the context's kill does not end the run, or CombinedOutput waits on a pipe that a child of the harness still holds after bash is killed. Set `cmd.WaitDelay` so the wait returns soon after the kill, and kill the harness's whole process group if the layer rules allow it (AGENTS.md's Go layers). Then find why the harness can run over 10 minutes on macOS's bash 3.2: time its passes on a macOS runner and fix the slow or stuck one.

It lands in Go where the code it changes is ported or being ported (AGENTS.md's Go-first rule).

**Done when:**
- A harness that never ends (a test-only stand-in that sleeps) makes TestBashCompare fail with the harness's own timeout message before go test's deadline, on Linux and on macOS (macos-tests in the merge queue); the PR quotes the line.
- The PR names the pass that ran long on macOS and what changed, with the times before and after from a macOS run.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
