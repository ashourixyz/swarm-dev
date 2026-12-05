---
kind: code
status: blocked
epic: helpers-reports
port: true
depends_on: [sections-input-files, retro-go-sections, helpers-shared-base, helpers-shared-sections]
needs: sections-input-files: Input's Store and Repo. retro-go-sections (helpers-shared-sections, no PR yet): the retro context from argv's 8 keys (internal/sections/retro.go), the bin/sections/retro/ marker rule, and retro_report.py running a marked section through _section, whose error lines this runner prints the same.; helpers-shared-base (the store file methods) and helpers-shared-sections (the runner that sends a ported section through the binary): this epic is planned ahead of them, so every story waits until both land
touches: [internal/sections/run.go, internal/sections/run_test.go, internal/sections/testdata/run.json, cmd/swarm/retrosections.go, cmd/swarm/retrosections_test.go, bin/ported/_retro-sections, internal/layers/imports_test.go:allowedStd]
estimate_lines: 250
easy: false
---

# The binary's _retro-sections entry: retro_report.py's runner in Go, which bash does not run yet

Needs Input's Store and Repo from sections-input-files, and the retro context and marker rule from retro-go-sections. Go that bash does not run yet: oj-switch switches retro to it, once the last list is Go. retro_report.py's runner (:12-32) as Go, in internal/sections/run.go:
- Run(runner, names, input) prints each section under `## <name>`, with a blank line before every heading but the first, and runs each with the context. The names are the markers under bin/sections/<runner>/, in name order, read through Input.Store.
- Its error lines are the ones retro_report.py prints for a Go section, as retro-go-sections makes it run one (flow_report.py's run_go, https://github.com/redscaresu/swarm-dev/pull/1252). A failing exit prints `error: <name>: exit <n>`. A marker with no Go section prints the _section entry's line on stderr and `error: <name>: exit <its code>`.
- A panic is recovered. It prints `error: <name>: exit <n>`, with the code the binary exits with on a panic, and the panic's value and goroutine stack on stderr, as a _section run printed them. So the traceback is kept: a Go stack, where Python printed its own.
- The rest still run, and it exits 1 when any failed.
Entry _retro-sections <tag> <day> <project> <board> <events> <findings> <memory> <findings_open> in cmd/swarm/retrosections.go. Marker bin/ported/_retro-sections. Bash will run it only through binary_run, which logs nothing (docs/port/README.md § Two forms), and no fixture runs it through swarm.sh. So it stays out of READ_ONLY_COMMANDS, as _ci-gate and _section do, and this story leaves bin/swarm.sh:884 and tests/events_test.sh:181 alone. It names no SWARM_ name: the sections read SWARM_FINDING_REVIEWERS through Input.Getenv, and a Go runner needs no SWARM_LIB. So docs/port/swarm-names.tsv does not change here, and oj-switch drops retro_report.py from those rows.
The Go test starts no python3, so it outlives the .py (internal/trust/trust_test.go's pattern): each case's answer sits in internal/sections/testdata/run.json, recorded once from retro_report.py over a temp tree whose sections are the test binary's sections with markers, run with the test binary as SWARM_SECTION_BIN, as retro-go-sections' test runs it (two that print, one that exits 3, one that panics, and a marker with no section), and the PR shows that python3 run.


From its codex review: the recovered panic's stack trace needs runtime/debug (or runtime), which internal/layers/imports_test.go's allowedStd does not allow. This story adds that one import to the allowance, for this package only, with a layer test that another package importing it still fails.

**Done when:**
- (1) A Go test runs Run over those sections: stdout and exit equal the recorded ones byte for byte, and so does stderr for each but the panic. For the panic, stderr holds its value and a goroutine stack. With every section passing, it exits 0. (2) On a worktree copy without .git it goes red when a failing section stops the run, when the names are not sorted, when a panic is not recovered (a later section does not run), and when the stack is dropped. The PR quotes the FAIL lines. (3) tests/events_test.sh and tests/port_swarm_names_test.sh pass. (4) go test ./... and scripts/select-tests.sh --run pass.
- internal/layers/imports_test.go allows runtime/debug for this package alone, and a test shows another package importing it fails.
