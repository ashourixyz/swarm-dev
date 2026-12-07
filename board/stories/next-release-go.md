---
kind: code
status: blocked
epic: port-next
port: true
depends_on: [release-reads-wiring, release-stage-switch, release-stage-go, release-fixes-go, retro-gate-go, stage-gate-go, foundation-exit, port-release-gates]
needs: release-reads-wiring: release.Reads; release-stage-switch: release.ReleaseDue; release-stage-go: release.ReleaseStage; release-fixes-go: release.Fixes; retro-gate-go: release.RetroDone; stage-gate-go: release.VersionGT; the epics this one waits on (foundation-exit, port-release-gates): this epic is planned ahead of them, so every story waits until they land
touches: [internal/next/release.go, internal/next/release_test.go, internal/next/testdata/release/]
estimate_lines: 180
easy: false
---

# Go that nothing runs yet: next's release and retro steps, over internal/release

Needs release-reads-wiring (release.Reads, which it hands every release call), release-stage-switch (release.ReleaseDue), release-stage-go (ReleaseStage), release-fixes-go (Fixes), retro-gate-go (RetroDone) and stage-gate-go (VersionGT). Adds internal/next/release.go: the release arm of next_step (bin/lib/board.sh:646-672) with release_bare (:702) and retro_step (:814), rule for rule: the step and why lines, the patch and minor split, the lowest done retro file above the tag's minor (git ls-tree of the base's retros through iface.Repo), the retro step's --since tag and its board-outside-the-repo text, and the release-held: line. It calls release's functions in-process with the report's Reads, keeps no copy of a gate rule, and edits nothing under internal/release. Unexported names start with release. Go testdata records the bash's outputs.

**Done when:**
- (1) The Go test passes, each want as the bash gave it: a tag that is not x.y.z, a patch, a minor with a done retro, a minor with none, a failed fixes read, a stage release with and without its retro, a held stage's patch and a board outside the repo.
- (2) On a worktree copy without .git, it goes red when a patch-version retro file selects a release, and when the retro step's --since keeps a patch tag. The PR quotes the FAIL lines.
- (3) go test ./..., the layer checks (internal/layers) and scripts/select-tests.sh --run pass.
