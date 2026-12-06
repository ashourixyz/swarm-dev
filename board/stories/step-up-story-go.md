---
kind: code
status: blocked
epic: port-step-up
port: true
depends_on: [base-port, brief-go, frame-report-fields, close-decide-go, tell-ladder-fixtures, nopy-expect, readers-exit, port-story, port-close]
needs: base-port: RepoDir; brief-go: the Go worktree_for copy; frame-report-fields: AGENT_KINDS; close-decide-go: the Go agent_kind membership; tell-ladder-fixtures: the differential cover; nopy-expect: FX_EXPECT; the epics this one waits on (readers-exit, port-story, port-close): this epic is planned ahead of them, so every story waits until they land
touches: [internal/stepup/story.go, internal/stepup/story_test.go, cmd/swarm/step_up_story.go, bin/ported/_step-up-story, bin/lib/lifecycle.sh:step_up_story, tests/diff_fixtures_step_up_story.sh, tests/nopy_list.txt:step_up_story_body line, tests/speed_list.txt:step_up_story_body line, docs/port/exit-codes.tsv:_step-up-story rows, scripts/test-map.tsv:internal/stepup row, docs/port/fields.tsv:held_by, kind, repo, status rows]
estimate_lines: 230
easy: false
---

# The step-up's story check is Go, and bash's step_up_story runs the binary

Needs base-port's RepoDir, brief-go's Go copy of worktree_for (board/epics/port-story.md:41), frame-report-fields' AGENT_KINDS with close-decide-go's Go agent_kind membership (no third copy), and nopy-expect. Differential cover: tell-ladder-fixtures' step-up. New rules package internal/stepup, story.go: Story (step_up_story, bin/lib/lifecycle.sh:906-927): every refusal in its order, word for word (no story, not ready, not an agent's kind, held_by:, the repo dir, no worktree, the PR list failing, a merged or auto-merging PR), giving the repo dir, the open PR's URL or none, and gh's list. gh pr list runs through iface.CodeHost under context.WithTimeout of a named constant: bash has none, so a cut reads as the list failing, with its line. Entry `_step-up-story <slug>` in cmd/swarm/step_up_story.go, with its marker, printing the three on three lines or dying with the refusal. Bash step_up_story becomes a binary_run call that sets STEP_SRC, STEP_PR and STEP_PRS from those lines and dies in its caller's shell, as goal-preflight-go's wrapper does, for step_up, step_up_resume and top_rung_hold (P3). Body fixture fx_step_up_story_body in a new tests/diff_fixtures_step_up_story.sh. Its nopy line names python3, awk, sed, perl and curl and each other program the deleted bash started, and its name goes on tests/speed_list.txt. docs/port/fields.tsv's held_by, kind, repo and status rows point read_by at internal/stepup/story.go:Story in place of step_up_story (docs/port/fields.tsv:14).

**Done when:**
- (1) go test ./internal/stepup/ passes with Story's cases recorded from the bash: each refusal, an open PR, none, a closed one, and gh failing and cut. (2) tests/escalate_ladder_test.sh, escalate_triggers_test.sh, ladder_top_rung_test.sh and tell_arms_test.sh pass; tests/diff_run.sh --base <base> <head> is clean on tell-ladder-fixtures' fixtures and fx_step_up_story_body; tests/nopy_test.sh passes with the new line; the speed job's log has its row within its bounds. (3) On a worktree copy without .git each goes red: an auto-merging PR let through, held_by: ignored, STEP_PR left empty by the wrapper. The PR quotes the FAIL lines. (4) step_up_story's body is the binary_run call and its line reads. gofmt -l . prints nothing; go vet ./..., go test ./... (internal/layers included) and tests/port_fields_test.sh and scripts/select-tests.sh --run pass.
