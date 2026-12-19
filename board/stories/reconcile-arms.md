---
kind: code
status: blocked
epic: port-reconcile
port: true
depends_on: [close-arms, close-switch, readers-exit, port-tell]
needs: close-arms and close-switch: named when they edited the same read-only lines, before each read-only command became a file of its own; the epics this one waits on (readers-exit, port-tell): this epic is planned ahead of them, so every story waits until they land
touches: [bin/swarm.sh:reconcile bridge arms, bin/lib/lifecycle.sh:close_when_idle, cmd/swarm/reconcile_arms.go, cmd/swarm/reconcile_arms_test.go, tests/reconcile_arms_test.sh, docs/port/exit-codes.tsv:reconcile arm rows, scripts/test-map.tsv:tests/reconcile_arms_test.sh row, bin/readonly/_restack-children, bin/readonly/_pull-board-repo, bin/readonly/_close-idle-start, bin/readonly/_green-mains, tests/readonly/_restack-children, tests/readonly/_pull-board-repo, tests/readonly/_close-idle-start, tests/readonly/_green-mains]
estimate_lines: 230
easy: false
---

# The bash rules this epic's Go calls and does not own get one-call arms, and one Go func bridges each

Needs close-arms and close-switch (see the Re-read note); nothing from this epic. close_when_idle's starter stays bash (port-close's plan); restack_children (bin/lib/lifecycle.sh:3414) and pull_board_repo (:515) have no Go on the board; green_mains (bin/lib/merge.sh:2284) is ported by mainfix-switch, which reconcile-switch must not wait on. New dispatch arms, in one block, each one call of its function, printing and exiting as it does: `_restack-children <slug> <url>...`; `_pull-board-repo`, PULL_WHY on stderr and exit 1 on a failed pull; `_close-idle-start <name> <pane> <pid>`; `_green-mains`. close_when_idle gains an optional pid argument, `$$` when absent, so the Go passes its own swarm.sh's pid. Each arm is a file bin/readonly/<name> with an empty tests/readonly/<name> (bin/swarm.sh:779-786), so a bridged call logs no command line, as bash's in-process call logs none. New cmd/swarm/reconcile_arms.go holds one Go func per arm that calls bridge() (cmd/swarm/bridge.go), the one copy review-switch, reconcile-switch and mainfix-switch call. Go-first: the PR names who ports each: pull_board_repo port-board-pr; green_mains mainfix-switch; close_when_idle's starter stays bash (port-close); restack_children none yet, said under contradictions. docs/port/exit-codes.tsv gains each arm's rows.

Re-read (2026-12-19, reread-port-reconcile, main 19ba193f): fetch_branch is Go on main (the `_fetch-branch` entry over internal/base's FetchBranch, already read-only), so it needs no arm and mainfix-switch calls it in process. A read-only command is now a file of its own, so this story shares no line with close-arms (merged, #2444) or close-switch. The depends_on lines stay.

**Done when:**
- (1) New tests/reconcile_arms_test.sh drives each arm through swarm.sh: a stacked child nudged and a story with none; a pull that succeeds, one that fails with its why on stderr and exit 1; close_when_idle's waiter started with the pid given, and with `$$` when none is; `_green-mains` clearing a red whose base is green. (2) A Go test runs each bridge func against a stub swarm.sh and checks the argv and the exit it passes back. (3) Each case goes red on a worktree copy without .git with its arm's exit inverted or an argument dropped; the PR quotes the FAIL lines. (4) tests/events_test.sh passes, and running an arm adds no line to events.tsv. gofmt -l . prints nothing; go vet ./... and go test ./... pass, the layer checks included. shellcheck and make check pass; scripts/select-tests.sh --run passes.
