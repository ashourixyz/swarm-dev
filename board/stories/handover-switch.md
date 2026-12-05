---
kind: code
status: blocked
epic: helpers-reports
risk: high
port: true
depends_on: [handover-copy-go, handover-slugs-go, handover-notes-go, handover-keep-list, nopy-expect, helpers-shared-base, helpers-shared-sections]
needs: handover-copy-go: Readable, Keep and CopyTree. handover-slugs-go: KnownSlugs and OwnPanes. handover-notes-go: the snapshot and RESTORE.md text. handover-keep-list: tests/diff_fixtures_handover.sh's fx_handover and fx_handover_gh_down, which this is judged on. nopy-expect: FX_EXPECT in tests/nopy_test.sh.; helpers-shared-base (the store file methods) and helpers-shared-sections (the runner that sends a ported section through the binary): this epic is planned ahead of them, so every story waits until both land
touches: [internal/handover/handover.go, internal/handover/handover_test.go, cmd/swarm/handover.go, cmd/swarm/handover_test.go, bin/ported/_handover, bin/lib/handover.py, bin/lib/handover.sh:handover_report, bin/lib/handover.sh:header comment, tests/handover_test.sh:header comment, docs/port/copies.tsv:handover.py row, scripts/test-map.tsv:handover row, tests/diff_fixtures_handover.sh:fx_handover, tests/speed_list.txt:handover line, tests/nopy_list.txt:fx_handover line]
estimate_lines: 250
easy: false
---

# handover's copy runs as the binary's _handover entry, and handover.py is gone

Needs the Go from handover-copy-go, handover-slugs-go and handover-notes-go, handover-keep-list's fixtures, and nopy-expect's FX_EXPECT. handover's copy runs as Go. internal/handover gains main's order (:278-293): with no .swarm/ it still makes swarm/; memory is copied only when named; the board repo is named only when the board's checkout is not the project's; then the summary line.
- Entry _handover <out> <swarm> <memory> <checkout> <commit> <branch> <project> in cmd/swarm/handover.go reads HANDOVER_PRS, HANDOVER_PRS_ERR, HANDOVER_AGENTS, HANDOVER_AGENTS_ERR and HANDOVER_BOARD, and the time through clock.UTCNow. With other than 7 arguments it exits 1 and writes nothing, as handover.py's unpack fails before its first write (:279). `swarm.sh _handover` run by hand skips handover_report's out-folder checks (bin/lib/handover.sh:41-66), which makes it no wider than running python3 bin/lib/handover.py by hand.
- handover_report's handover.py line (bin/lib/handover.sh:104-106) runs `binary_run _handover` with the same arguments and environment. Nothing else in it changes: port-board-writers ports the rest. Marker bin/ported/_handover. handover writes files and is logged, so _handover stays out of READ_ONLY_COMMANDS.
- Delete bin/lib/handover.py and its docs/port/copies.tsv row (clock :22). Fix the lines that name it: bin/lib/handover.sh:3 and :102, tests/handover_test.sh:2, and scripts/test-map.tsv's handover comment (:26-27).
- scripts/test-map.tsv's handover row becomes `bin/lib/handover.sh internal/handover/** cmd/swarm/handover*.go`, mapped to tests/handover_test.sh and tests/nopy_test.sh, the row's floor now and the Go row's floor (:70). It stays above the go.mod row, since select_tests takes the first row a path matches (:57-59).
- No Go test in this epic starts python3 for handover.py: each story recorded the Python's answers as testdata. So no test is deleted here.
- P13: bin/lib/handover.sh:104 is handover's one python3 start, so fx_handover itself goes on tests/nopy_list.txt with python3. fx_handover gains FX_EXPECT `handover: wrote `. tests/speed_list.txt gains handover.


From its codex review: deleting bin/ported/_handover cannot make fx_handover run Python, since handover_report calls binary_run _handover directly and binary_run reads no marker (bin/lib/binary.sh:371). The mutation proof breaks the call site instead (or a body fixture picks its implementation by the marker), so the proof can go red.

**Done when:**
- (1) tests/diff_run.sh --base <base> <head> is clean on fx_handover and fx_handover_gh_down, or each difference is in scripts/allow/stage-2/handover-switch.md. The files stream shows no session log, no session id and no credential-named file copied, and the calls include gh pr list and herdr agent list. (2) tests/handover_test.sh passes. (3) Its mutation proofs, repeated on the Go on a worktree copy without .git: handover_test.sh goes red when CopyTree copies a *.jsonl, when Scrub leaves agents.tsv's session column, when CredentialNamed is skipped, and when Keep matches every path. The PR quotes the FAIL lines. (4) A Go test in cmd/swarm: _handover with 6 and with 8 arguments exits 1 and leaves the out folder empty. (5) tests/nopy_test.sh passes with fx_handover's line. On a worktree copy without .git it goes red with bin/ported/_handover deleted, since handover then runs python3. (6) `scripts/select-tests.sh` for a change to internal/handover/copy.go and to cmd/swarm/handover.go names tests/handover_test.sh and tests/nopy_test.sh; the PR quotes it. (7) tests/events_test.sh, tests/port_copies_test.sh, go test ./... and scripts/select-tests.sh --run pass.
