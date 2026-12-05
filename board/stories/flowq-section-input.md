---
kind: code
status: blocked
epic: helpers-flow-queues
port: true
depends_on: [sections-input-files, go-flow-sections, helpers-shared-base, helpers-shared-sections]
needs: sections-input-files (helpers-reports, no PR yet): Store and Repo in sections.Input and runSection, the lines this story changes next. go-flow-sections (helpers-shared-sections, open PR https://github.com/ashourixyz/swarm-dev/pull/1252): flow_report.py's run_go, the _section entry and its section test. iface.CodeHost's Run and internal/adapter/gh's host are on main (ci-gate-go-gh, https://github.com/ashourixyz/swarm-dev/pull/1221; internal/iface/iface.go:21-28).; helpers-shared-base (the store file methods) and helpers-shared-sections (the runner that sends a ported section through the binary): this epic is planned ahead of them, so every story waits until both land
touches: [internal/sections/sections.go:Input, internal/sections/sections.go:ExitReported, internal/sections/flow_fail_fixture.go, cmd/swarm/section.go:runSection, cmd/swarm/section_test.go:Input code host case, bin/lib/flow_report.py:run_go, bin/lib/flow_report.py:header comment, tests/flow_sections_test.sh:failing Go section check]
estimate_lines: 190
easy: false
---

# A Go flow section reaches gh through the code host, and one that fails prints its message under its heading as a .py section does

Needs Store and Repo from sections-input-files and run_go from go-flow-sections; CodeHost is on main.
- sections.Input gains CodeHost (iface.CodeHost), which runSection fills with the gh adapter, so a section calls gh only through it, each call with its bound (report.GH). ci_health is the one section here that calls gh.
- The epic keeps a failing section's `error: <name>: <message>` line and flow's exit 1 (board/epics/helpers-flow-queues.md:11). go-flow-sections' run_go prints `error: <name>: exit <rc>` for a Go section that exits non-zero, and the message is lost to stderr. Input gains Name, which runSection fills from the call, and a method Fail(msg): it writes `error: <Name>: <msg>` and a newline to Stdout and returns ExitReported, a code the binary uses for nothing else (cmd/swarm/main.go's codes). run_go then marks the run failed and prints no line for ExitReported, and prints `error: <name>: exit <rc>` for any other non-zero code, as now. The code is named once in Go and once in flow_report.py, each comment naming the other.
- internal/sections/flow_fail_fixture.go: a fixture section (Fixture: true, so no marker names it) that fails through Fail("boom"), for the runner's test.
- flow_report.py's header comment, and every doc line that says what a failing Go section prints, say so.

**Done when:**
- (1) A Go test in cmd/swarm registers a test-only section that runs gh through Input.CodeHost; run through the _section entry with a stub gh on PATH, it prints the stub's answer. (2) tests/flow_sections_test.sh runs flow_report.py over a copy of bin/ with markers for the fail fixture and a second fixture section: flow prints `## <fail fixture>`, then `error: <fail fixture>: boom`, then the second section's output, and exits 1; a fixture section that exits 2 still prints `error: <name>: exit 2`. (3) On a worktree copy without .git, (1) goes red when runSection leaves CodeHost nil, and (2) goes red when run_go prints `exit <rc>` for ExitReported and when it leaves the run passing. The PR quotes the FAIL lines. (4) go test ./internal/layers/, go test ./... and scripts/select-tests.sh --run pass.
