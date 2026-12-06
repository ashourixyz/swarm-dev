---
kind: code
status: blocked
epic: port-next
port: true
depends_on: [retro-reads-go, stage-gate-go, hld-plan-go, foundation-exit, port-release-gates]
needs: retro-reads-go: internal/epicguard's exported NewestTag; stage-gate-go: release.StageOf and release.VersionGT; hld-plan-go: hld_due; the epics this one waits on (foundation-exit, port-release-gates): this epic is planned ahead of them, so every story waits until they land
touches: [internal/next/stage.go, internal/next/stage_test.go, internal/next/testdata/stage/]
estimate_lines: 220
easy: false
---

# Go that nothing runs yet: the stage step and the HLD reads next's later arms make

Needs retro-reads-go (internal/epicguard's exported NewestTag), stage-gate-go (release.StageOf and VersionGT) and hld-plan-go (hld_due). Adds internal/next/stage.go, rule for rule: StageDue (bin/lib/board.sh:1933, and the `stage v<T>` step's why), StagedDraft (:1910), StagePROpen (:1927), StageWorktrees (:1962) and HLDBlocked (:2433). Git through iface.Repo with a bound; no read when no draft is staged, as today. It calls NewestTag and release's two in-process and keeps no copy. Unexported names start with stage. Go testdata records the bash's outputs over git fixtures.

**Done when:**
- (1) The Go test passes, each want as the bash gave it: no staged draft (no git read), a staged draft below and at the newest tag, its stage PR worktree, a blocked HLD and one free.
- (2) On a worktree copy without .git, it goes red when StageDue compares versions as text, and when a staged draft with an open stage PR is offered. The PR quotes the FAIL lines.
- (3) go test ./..., the layer checks (internal/layers) and scripts/select-tests.sh --run pass.
