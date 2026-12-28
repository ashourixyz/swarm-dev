---
kind: code
status: ready
epic: port-frame
port: true
depends_on: []
touches: [cmd/swarm/lead_reads.go, cmd/swarm/lead_reads_test.go, cmd/swarm/lead_bases.go:lead-reads call, cmd/swarm/lead_heads.go:lead-reads call, cmd/swarm/lead_lines.go:lead-reads call, cmd/swarm/lead_stuck.go:lead-reads call, bin/swarm.sh:dispatch _lead-reads, bin/readonly/_lead-reads, tests/readonly/_lead-reads, bin/lib/lifecycle.sh:lead_bridge_reads, bin/lib/lifecycle.sh:lead_bridge_text, "tests/diff_fixtures_builder_model.sh:arm-lead-reads-go cases", "tests/diff_fixtures_fix_reads.sh:arm-lead-reads-go cases", "tests/diff_fixtures_lead_bases.sh:arm-lead-reads-go cases", "tests/diff_fixtures_lead_heads.sh:arm-lead-reads-go cases", "tests/diff_fixtures_lead_lines.sh:arm-lead-reads-go cases", "tests/diff_fixtures_lead_plans.sh:arm-lead-reads-go cases", "tests/diff_fixtures_lead_wait_body.sh:arm-lead-reads-go cases", "tests/diff_fixtures_lines_body.sh:arm-lead-reads-go cases", "tests/diff_fixtures_noagent_body.sh:arm-lead-reads-go cases", "tests/diff_fixtures_prompt_body.sh:arm-lead-reads-go cases", "tests/diff_fixtures_queue_body.sh:arm-lead-reads-go cases", "tests/diff_fixtures_stuck_body.sh:arm-lead-reads-go cases", "tests/lead_reads_test.sh:arm-lead-reads-go cases", "tests/name_cut_test.sh:arm-lead-reads-go cases", "tests/no_agent_test.sh:arm-lead-reads-go cases", "tests/plan_lines_test.sh:arm-lead-reads-go cases", "tests/report_deadline_test.sh:arm-lead-reads-go cases", "tests/review_agent_test.sh:arm-lead-reads-go cases", "tests/review_handoff_gaps_test.sh:arm-lead-reads-go cases", "tests/stuck_work_watch_test.sh:arm-lead-reads-go cases", "tests/swarm_commands.sh:arm-lead-reads-go cases", "tests/unmerged_conflict_test.sh:arm-lead-reads-go cases", "tests/diff_fixtures_lead_prs.sh:arm-lead-reads-go cases", tests/wait_pr_deadline_test.sh:arm-lead-reads-go cases, tests/timeouts_test.sh:arm-lead-reads-go cases]
estimate_lines: 300
easy: false
---

# The lead's PR and agent lines read in process, with no bash bridge

`_lead-reads` (cmd/swarm/lead_bases.go:237, lead_heads.go:169, lead_lines.go:305, lead_stuck.go:179) runs bash's lead_bridge_reads (bin/lib/lifecycle.sh:440), fourteen kinds: holds, dropped-what, review-pass, conductor, label-record, red-checks, ci-data, clear-red, claude-agents, process-info, builder-model, build-exists, manual-slug and pr-held. Nearly every helper they call is a one-line start of the binary already, so each kind becomes the call it ends in. The rule to keep is the bridge's own: a failed or hung read is an error that names it, never an empty answer. Past 300 lines, the PR stops at the kinds done, leaves the arm for the rest and tells the lead, who files them.

Constraints: every line, exit code, file, log line and call order stays as the bash gives it, on success and on each failure: the Go does what the arm does, in process, with no bash start. A read the bash bounds keeps its bound. The arm, and each bash function only it used, are deleted in the same PR, so each rule keeps one implementation. A bash function another bash caller still uses stays, and the PR names that caller. Line numbers are from the v0.49.1 tree. When the build needs a file outside `touches`, the PR says so and the lead adds it.

Filed on 2026-12-27 from stage3-exit's step 4 record: no story named this arm, and frame-go-wire stops on any bash arm still live.

**Done when:**
- (1) `_lead-reads` is gone from dispatch, and no Go file names it. (2) The differential fixtures that reach the arm are clean against the base, with one added for each path none reached. (3) On a worktree copy without .git, each rule named above, broken in the Go, turns a test red; the PR quotes the FAIL lines. (4) gofmt -l . prints nothing; go vet ./..., errcheck, go test ./... and scripts/select-tests.sh --run pass.
