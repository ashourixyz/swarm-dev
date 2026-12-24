---
kind: code
status: blocked
depends_on: [upg-detach-go]
needs: "upg-detach-go: internal/upgraderun/detach.go, the Go detached start that this story gives a fixed folder"
touches: [internal/upgraderun/detach.go:the detached run's folder, internal/upgraderun/detach_test.go:a removed caller folder]
estimate_lines: 60
easy: true
fix: true
---

# Run the detached upgrade in the project's root, not in the caller's folder

Needs upg-detach-go's internal/upgraderun/detach.go, the Go detached start.

The detached upgrade worker runs in its caller's folder, as `nohup python3 ... &` does in bash (bin/lib/lifecycle.sh:1312), and bridgeStart sets no Dir either. The release steps run `swarm.sh merge --release --upgrade` and then remove the release worktree. When the caller ran in that worktree, the worker's folder goes away under it. Every shell it starts then prints `shell-init: error retrieving current directory: getcwd`, and every conductor's state read gives no answer. The run ends "1 moved, 11 left" with exit 1. This happened twice on the lead's machine: the v0.48.4-era release, and v0.48.8 on 2026-12-23. The fix both times was to run the installed copy's `swarm.sh upgrade` again from the main checkout.

Start the detached worker with its folder set to the project's root (PROJECT_DIR, the main checkout), whatever folder the caller is in. Change nothing else about the start.

**Done when:**
- A Go test in internal/upgraderun starts the detached worker from a temp folder, removes that folder before the worker's first round, and shows the worker's rounds run in the project root and its state reads answer.
- With the folder rule broken (the caller's folder kept), the test goes red. The PR quotes the FAIL line.
- `gofmt -l .` prints nothing. go vet ./..., errcheck, go test ./... and scripts/select-tests.sh --run pass.
