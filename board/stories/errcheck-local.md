---
kind: code
status: blocked
depends_on: [go-siblings-list-file-union]
needs: go-siblings-list-file-union (both edit scripts/select-tests.sh)
touches: [scripts/select-tests.sh:go checks, Makefile:check, AGENTS.md:Before you open a PR]
estimate_lines: 50
easy: true
---

# Run errcheck before a push, as go-checks does

From the v0.45.0 retro (memory note swarm-dev-diff-run-local-gotchas). The go-checks job runs errcheck, pinned in .github/workflows/go.yml, but nothing local does, so an unchecked `os.Unsetenv` went red only on CI. errcheck was a recurring finding on 3 PRs in the window.

Change: on a branch that changes a .go file, scripts/select-tests.sh --run runs errcheck at the version go.yml pins, over ./..., and fails on its output. With errcheck not installed, it prints the `go install` line to run and fails. AGENTS.md's list before a PR names it.

**Done when:**
- (1) A test with an errcheck stub: a .go change runs it and fails on its output; a branch with no .go change does not run it.
- (2) Breaking the gate turns the case red; the PR quotes the FAIL line.
- (3) scripts/select-tests.sh --run passes.
