---
kind: code
status: blocked
epic: port-reconcile
port: true
depends_on: [ci-gate-switch, store-start-methods, readers-exit, port-tell]
needs: ci-gate-switch: ci_gate's Go as the one copy. store-start-methods: internal/dirlock.; the epics this one waits on (readers-exit, port-tell): this epic is planned ahead of them, so every story waits until they land
touches: [internal/fixmain/clear.go, internal/fixmain/clear_test.go, docs/port/locks.tsv:ClearRed take site row]
estimate_lines: 290
easy: false
---

# Go that nothing runs yet: a red main cleared, and wait --lead's fix-main run, in internal/fixmain

Needs ci-gate-switch's Go ci_gate (the base, fixed and required modes as the one copy), store-start-methods' internal/dirlock and port-lead-queue-prs' lead_nwo, taken as a func (the lead names its slug, contradictions). New internal/fixmain/clear.go, rule for rule: ClearRed (clear_red_main, bin/lib/merge.sh:2619: the key's newest red matched as text, its names split as the awk splits them, ci_gate fixed within BASE_CI_WAIT with the frame's board paths, then under the fix lock only while that red is still the newest, main-green and the retire with `-`); GreenMains (:2641: each red base's head read within BASE_HEAD_WAIT); Run (main_red_run, bin/lib/lifecycle.sh:4220: the argument dies, lead_nwo, the head read, ci_gate base, the stale:, not required:, absent: lines, ci_gate required, then Write with no target). The red mains, the retire and Write are funcs in its Deps, filled by fix-main-switch alone. docs/port/locks.tsv gains the Go take site's row for ClearRed. The awk and python3 starts go (P13). Its unexported package-level names start with its file's stem, so stories sharing the package cannot collide.

**Done when:**
- (1) Go tests with fakes cover: a key with no red; fixed false and a failed read clearing nothing; a red logged meanwhile clearing nothing; main-green and the retire; GreenMains with a head unread; Run's every die and every stale:, not required: and absent: line, and a red handed to Write with its names. (2) Each goes red on a worktree copy without .git with its rule broken; the PR quotes the FAIL lines. (3) Go testdata holds outputs recorded by running the bash on main over the same cases (the PR names the command that recorded them), and the Go tests match them, so no fixture story of this epic is needed first. tests/port_locks_test.sh passes. gofmt -l . prints nothing; go vet ./... and go test ./... pass, the layer checks included.
