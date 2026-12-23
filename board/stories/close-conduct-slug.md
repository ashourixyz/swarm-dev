---
kind: code
status: ready
fix: true
loop: true
depends_on: []
touches: [internal/closepanes/panes.go:ClosePanes conductor check, internal/closepanes/panes_test.go:conduct slug builder case, cmd/swarm/close.go:working refusal]
estimate_lines: 80
easy: true
---

# swarm.sh close closes a builder whose slug starts with conduct-

`swarm.sh close` takes any name that starts with `conduct-` as a conductor (internal/closepanes/panes.go:152, `conductPrefix`). So it reads the builder of a story whose slug starts with `conduct-` as the conductor of an epic, and refuses it as "working" until "no Finish PR of its is open".
On 2026-12-23 port-conduct's conduct-go builder (pane w5A:pY) had merged (#2701), and herdr listed its pane as `done`. Even so, `swarm.sh close conduct-go` refused four times: "close: conduct-go is working, so nothing was closed: close it again once it is idle and no Finish PR of its is open". Every `swarm.sh reconcile` in between failed on that close, and the drive's tick logged "swarm.sh reconcile failed (exit 1)". The lead got past it only by `herdr pane close w5A:pY` by hand. The epic has two more such stories (conduct-brief-go and conduct-names-go merged earlier) and others under other epics.
stall-conduct-slug (#2507) fixed the same mistake in `wait --past`.

Tell a conductor from a builder the way stall-conduct-slug did: a name is a conductor only when the agents' records say its kind is conductor (or no story on the board has that slug), never by the `conduct-` prefix alone. A real conductor's close, its Finish PR wait included, stays as it is.

This is the swarm's own loop (close and reconcile), so it is loop: true.

**Done when:**
- internal/closepanes/panes_test.go has a case where a builder recorded as a builder, named `conduct-x` for story `conduct-x`, idle in herdr, closes on the first try with no Finish PR check. It also has a case where a conductor `conduct-<epic>` still waits on its open Finish PR. The first fails with the change reverted, and the PR quotes the FAIL line.
- gofmt -l . prints nothing; go vet ./..., errcheck and go test ./... pass; scripts/select-tests.sh --run passes.
