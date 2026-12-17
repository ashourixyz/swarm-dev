---
kind: code
status: blocked
epic: port-tell
port: true
depends_on: [tells-files-go, tells-handoff-go, tell-check-go, bridge-starts, tell-arms, readers-exit, port-agent-starts]
needs: tells-files-go: internal/tells. tells-handoff-go: internal/tellhandoff and MoveNew. tell-check-go: internal/tellcheck. bridge-starts: the child run. tell-arms: the `_api-stopped` arm.; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/tell_check.go, cmd/swarm/tell_check_test.go, scripts/test-map.tsv:cmd/swarm/tell_check row]
estimate_lines: 220
easy: false
---

# Go that nothing runs yet: the queued-tell check and the strays entry, wired

Needs internal/tells (tells-files-go), internal/tellhandoff and the store's MoveNew (tells-handoff-go), internal/tellcheck (tell-check-go), bridge-starts' child run, and tell-arms' `_api-stopped` arm. cmd/swarm/tell_check.go adds two entries with no marker yet. `_tell-queue-check <name> <token>` runs Check, its Deps filled from tells' Dir and tellhandoff, with State's API stop through `_api-stopped` under the bounded form at TELL_HERDR_WAIT. Send's child is `bash <home>/bin/swarm.sh tell <slug> <kind> <body>` through bridge-starts' child run, with SWARM_TELL_QUEUED set to `<pane> <from> <tok>`, so main logs the delivery as any tell. Its usage die and exit codes are docs/port/exit-codes.tsv:178-179's. `_tell-strays` is for wait --lead (lead_wake, lifecycle.sh:4492-4493): Strays, then every .undelivered line as `cat .swarm/tells/*.undelivered` prints them, in the glob's order, and nothing with none.

From the plan PR's codex pass: tell-wire launches `_tell-queue-check` with `--herdr-wait <secs>` before `<name> <token>`. The checker accepts that option and keeps the two positionals after it, and a bounded queued-delivery test covers the launch.

**Done when:**
- A queued tell launched with --herdr-wait is delivered, in a bounded stand-in test.
- (1) cmd/swarm Go tests over the real store adapter in a temp dir, with a stub swarm.sh and herdr on PATH: a queued tell delivered once its agent reads idle, the child's argv and SWARM_TELL_QUEUED exactly as tell_queue_send passes them (agents.sh:2186-2191); three failed deliveries handed on with the child's last `swarm: ` line; `_tell-strays`'s output byte for byte against the bash's over two undelivered files and a stray whose check stopped. (2) On a worktree copy without .git, they go red with SWARM_TELL_QUEUED's fields swapped and with the undelivered lines printed in another order; the PR quotes the FAIL lines. (3) gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass; scripts/select-tests.sh --run passes; scripts/test-map.tsv maps cmd/swarm/tell_check.go.
