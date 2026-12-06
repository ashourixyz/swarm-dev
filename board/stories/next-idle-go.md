---
kind: code
status: blocked
epic: port-next
port: true
depends_on: [oosf-go, stage-gate-go, foundation-exit, port-release-gates]
needs: oosf-go: findingsopen.Open; stage-gate-go: release.StageOf and release.VersionGT; the epics this one waits on (foundation-exit, port-release-gates): this epic is planned ahead of them, so every story waits until they land
touches: [internal/next/idle.go, internal/next/idle_test.go, internal/next/testdata/idle/]
estimate_lines: 220
easy: false
---

# Go that nothing runs yet: next's idle: lines

Needs oosf-go (findingsopen.Open) and stage-gate-go (release.StageOf and VersionGT). Adds internal/next/idle.go, rule for rule from bin/lib/board.sh:931-1029: IdleEpicLines (the step's epic left out), IdleStage, PlanPROpen, IdleLines (the steps that offer findings, no buildable story, IDLE_CANDIDATES lines from findingsopen.Open in-process, the project line) and IdleWarned's warning text. Idle (touches_rows' --idle rows), PlannableEpics, EpicHasStories, EpicReadyStory, StagedDraft, BuildableStory, WorktreeFor and has_records (next-arms' `holds` kind) come in as funcs in IdleDeps. retro-port (port-reports) edits bash idle_lines to run `_out-of-scope-findings`; this Go calls Open itself and keeps no copy. Unexported names start with idle. Go testdata records the bash's outputs.

**Done when:**
- (1) The Go test passes, each want as the bash gave it: an epic that can start as draft, as later with stories and without, an active epic with no plan, one with a scope record, the epic the step names left out, a stage above the lowest, findings after a gate step and none while a story is buildable, and the warning when the rows fail.
- (2) On a worktree copy without .git, it goes red when the named epic gets a line, and when more than IDLE_CANDIDATES findings print. The PR quotes the FAIL lines.
- (3) go test ./..., the layer checks (internal/layers) and scripts/select-tests.sh --run pass.
