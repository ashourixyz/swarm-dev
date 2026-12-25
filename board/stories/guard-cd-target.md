---
kind: code
status: ready
depends_on: []
touches: ["internal/guard/lossrules.go:the main-checkout read", "internal/guard/lossrules_test.go:cd from outside the project cases", "internal/guard/run.go:the project read", "tests/merge_guard_test.sh:cd from outside the project cases"]
estimate_lines: 120
easy: false
fix: true
loop: true
---

# The guard refuses `cd <project> && git reset --hard` from a session whose cwd is outside the project

Found by pg-live-check on 2026-12-25. With the session's cwd at /Users/ehsanashouri/Work (above the swarm project), the tool call `cd /tmp/pglive.owG3ig || exit 1 && git reset --hard`, in a swarm project's main checkout with a tracked file changed, went through, and the change was dropped. The same call with the session's cwd inside the project is refused: `merge-guard: blocked (git reset --hard would drop work in the main checkout)`.

v0.48.10's Python guard lets it through too, so it predates the Go port. But it leaves a lead whose session sits above its repos (this board's lead does) with no guard on its own resets, checkouts and cleans in the main checkout. That is the one session the AGENTS.md rule ("The plugin's guard hook refuses these in any session, the lead's too") is for.

The loss-rules walk already follows a leading `cd` (internal/guard/lossrules.go:87, `w.d`). Find where the call's own cwd still decides the answer instead: the main-checkout read (:232-238 reads git dirs "for d, then for the cwd"), or the hook's project read (internal/guard/run.go, the gate that decides whether the call is in a swarm project at all). Make the rules use the directory the walk has reached, so a `cd` into a swarm project's main checkout counts as being there. A `cd` the shell would not run (one after `exit` or in `$( )`) moves nothing, as today.

**Done when:**
- go test ./internal/guard/: from a cwd outside any project, `cd <main checkout> || exit 1 && git reset --hard` with a tracked change is refused with the main-checkout line, and so are `git checkout -- <file>` and `git clean -fd` the same way. `cd <a worktree> && git reset --hard` passes as it does from inside. From a cwd outside, a command with no `cd` into a project passes as today.
- tests/merge_guard_test.sh: the same three refusals through the hook, with the hook's JSON cwd set outside the project.
- On a worktree copy without .git, making the rule read the call's cwd again goes red, and the PR quotes the FAIL line.
- The diff run's guard fixtures pass, with a stage allow entry naming each changed line if the fix changes a fixture's output.
- gofmt -l . prints nothing. go vet ./..., errcheck, go test ./... and scripts/select-tests.sh --run pass.
