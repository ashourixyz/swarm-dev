---
kind: code
status: blocked
epic: helpers-reports
port: true
depends_on: [go-flow-sections, helpers-shared-base, helpers-shared-sections]
needs: go-flow-sections (helpers-shared-sections, https://github.com/ashourixyz/swarm-dev/pull/1252): internal/sections' Input and Register, and the _section entry (cmd/swarm/section.go:runSection).; helpers-shared-base (the store file methods) and helpers-shared-sections (the runner that sends a ported section through the binary): this epic is planned ahead of them, so every story waits until both land
touches: [internal/sections/sections.go:Input, cmd/swarm/section.go:runSection, cmd/swarm/section_test.go:Input files case, scripts/test-map.tsv:internal/sections retro row]
estimate_lines: 90
easy: true
---

# A Go section reads files and runs git through the store and the repo that the _section entry hands it

Needs Input and the _section entry from go-flow-sections. sections.Input carries only Args, Getenv and the two streams. Every retro list reads files (retro_findings.py:7, retro_memories.py:57, retro_incidents.py:34, retro_reaped.py:17), and recurring runs git (recurring.py:26-29). Add Store (iface.Store) and Repo (iface.Repo) to Input. runSection fills them from the call's store and the git adapter. A section reaches files and git only through them, and time only through internal/clock.
Add a scripts/test-map.tsv row for the retro Go sections: internal/sections/retro_*.go and bin/sections/retro/* map to the tests the bin/lib/retro_*.py row names (:23-25) and the Go row's floor (:70). It sits above the go.mod row, since select_tests takes the first row a path matches (:57-59).

**Done when:**
- (1) A Go test in cmd/swarm registers a test-only section that reads a file through Input.Store and runs `git rev-parse HEAD` through Input.Repo. Run through the _section entry, it prints the file's text and the commit. (2) On a worktree copy without .git, the test goes red when runSection leaves either field nil. The PR quotes the FAIL. (3) `scripts/select-tests.sh` for a change to internal/sections/retro_x.go names tests/retro_test.sh and the Go floor; the PR quotes it. (4) go test ./... and scripts/select-tests.sh --run pass.
