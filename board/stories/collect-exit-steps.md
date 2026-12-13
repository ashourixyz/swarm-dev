---
kind: code
status: ready
epic: lead-loop
fix: true
touches: [internal/next/front.go:Front, internal/next/front_test.go:reported line case, internal/next/conduct.go:the reported say line, internal/next/testdata/conduct/expected.tsv:reported rows, tests/agent_names_test.sh:reported line check, tests/backlog_test.sh:reported line check, tests/conduct_backlog_test.sh:A_IDLE, tests/epic_finish_test.sh:reported line check, tests/events_tail_stall_test.sh:front line filter, tests/finished_test.sh:front line filter, tests/merge_board_note_test.sh:reported conductor check, tests/next_agents_test.sh:reported conductor check, tests/next_fixture.sh:past_reported, tests/next_test.sh:reported line checks, scripts/allow/stage-3/collect-exit-steps.md, commands/swarm.md:step 1 - the idle: conductor front line, commands/swarm.md:the idle: conductor arm, commands/swarm.md:the no conductor started: reasons, docs/reference-lead.md:§ The lead - next's front lines' idle: conductor item, docs/reference-building.md:the no conductor started reported sentence]
estimate_lines: 110
easy: true
---

# next's lines for a conductor that has reported name the steps to run, not a collect command

Issue 2037, second half. `idle: conductor <name> has reported (<time>), exit: collect it` (internal/next/front.go:121, and its doc at :78) and `no conductor started: <name> has reported; collect it first` (internal/next/conduct.go:522) name collect, which is no command. Collecting is /swarm's steps (commands/swarm.md:599-601): fetch, read the report, relay it, then swarm.sh close <agent>. Make both lines name those steps and end on the real command, such as `exit: read <its report file> and relay it, then swarm.sh close <name>`, with the report path as nextFrontReports found it. The `collect <name>` step line that follows (tests/agent_names_test.sh:59) stays. Change every place that states either line: commands/swarm.md (:91, :140, and :238-239, wrapped), docs/reference-lead.md:124, docs/reference-building.md:67-68 (wrapped), and every test that pins the old text. Other uses of 'collect it' are prose about a report, not these lines, and stay: bin/lib/lifecycle.sh:2642's close-when-idle text with tests/conductor_close_test.sh:195, cmd/swarm/drive.go:169, drive_test.go:853 and :889. The refusal half of 2037 is review-next-go's (port-review-agent).

**Done when:**
- internal/next's front test and the conduct expected rows hold the exact new lines, each naming the report's path and swarm.sh close <name>.
- Each command the new exits name is in swarm.sh's usage, and tests/doc_check_test.sh passes on the changed docs.
- The PR quotes a grep over bin, cmd, internal, commands, docs and tests for the two old texts, `exit: collect it` and `has reported; collect it first`, finding none. It also quotes the two wrapped sentences it changed by hand, docs/reference-building.md:67-68 and commands/swarm.md:238-239, which a one-line grep misses.
- tests/merge_board_note_test.sh's and tests/next_agents_test.sh's reported-conductor checks expect the new no conductor started: line.
- On a worktree copy without .git, with front.go's old exit restored, internal/next's front test and tests/next_test.sh go red; with conduct.go's old line restored, the conduct expected rows and tests/merge_board_note_test.sh go red. The PR quotes the FAIL lines.
- tests/diff_run.sh --base <base> HEAD passes with scripts/allow/stage-3/collect-exit-steps.md naming each changed line.
- gofmt -l . prints nothing; go vet ./..., errcheck ./..., go test ./... (the layer checks included) and scripts/select-tests.sh --run pass.
