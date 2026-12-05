---
kind: code
status: blocked
epic: port-board-readers
risk: high
port: true
depends_on: [dataset-switch, oj-go-join, rows-switch, flowq-body-fixture, flowr-runner-switch, finished-binary, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines]
needs: dataset-switch, oj-go-join, rows-switch, flowq-body-fixture, flowr-runner-switch, finished-binary: each edits the READ_ONLY_COMMANDS and RO_EXPECTED lines; this lands after them; board-store and the helper epics (helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines): this epic is planned ahead of them, so every story waits until they land
touches: [internal/plugin/plugin.go:Repo, internal/plugin/plugin_test.go:Repo cases, internal/plugin/testdata/, cmd/swarm/reader.go, cmd/swarm/reader_test.go, cmd/swarm/reader_plugin.go, bin/ported/_reader, bin/lib/merge.sh:plugin_repo, bin/swarm.sh:READ_ONLY_COMMANDS line, tests/events_test.sh:RO_EXPECTED line, tests/nopy_list.txt:fx_reader_plugin_body line, tests/diff_fixtures_plugin.sh]
estimate_lines: 220
easy: false
---

# Go reads the plugin's owner/name from plugin.json, adds the _reader entry, and bash's plugin_repo runs it

risk high and listed for the user: merge_pr and the release run plugin_repo. Add plugin.Repo to internal/plugin beside plugin.Version: the lower-cased owner/name from plugin.json's repository, with plugin_repo's answers (bin/lib/merge.sh:2805-2821) for a missing file, bad JSON, no repository field and a non-GitHub URL. Go testdata records the Python's outputs for each case, so the test outlives the Python. port-release-gates and port-release reuse it; they must not add a second copy. Add cmd/swarm/reader.go: the `_reader <form>` entry with a form table that each later form registers into from an init in its own file (cmd/swarm/reader_<form>.go), and its first form, plugin-repo, in cmd/swarm/reader_plugin.go. Add bin/ported/_reader, `_reader` in READ_ONLY_COMMANDS (bin/swarm.sh:888) and RO_EXPECTED (tests/events_test.sh:181). bash plugin_repo becomes one binary_run line, so its python3 goes; a non-zero exit stays plugin_repo's failure. Public fixture fx_reader_plugin_merge in tests/diff_fixtures_plugin.sh, the same command on both trees: `swarm.sh merge` under merge = agent on an own-repo internal/merge/ path, with plugin.json naming the repo, naming none, and unreadable. It adds its own fixture rather than wait for merge-reader-fixtures: that wait would make grants-port 4 deep. Body fixture fx_reader_plugin_body runs `_reader plugin-repo` on the binary directly, in config-port's pattern.

**Done when:**
- `go test ./internal/plugin/ ./cmd/swarm/` passes, with one case per plugin_repo outcome from the recorded outputs. plugin_repo is one binary_run line. tests/events_test.sh and tests/merge_protected_hold_test.sh pass. `tests/diff_run.sh --base origin/main HEAD` is clean for fx_reader_plugin_merge and fx_reader_plugin_body. tests/nopy_list.txt has `fx_reader_plugin_body python3 awk sed perl` and tests/nopy_test.sh passes. The PR body shows a FAIL from a worktree copy where the Go keeps the owner's case.
