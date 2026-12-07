---
kind: code
status: blocked
epic: port-next
risk: high
fix: true
depends_on: [next-switch, release-stage-switch, release-fixes-go, release-stage-go, release-reads-wiring, retro-reads-go, foundation-exit, port-release-gates]
needs: next-switch: cmd/swarm/next.go's wiring; next-stage-go: StageDue; next-release-go: the release arm's ReleaseDue call; release-stage-switch: ReleaseDue in internal/release/due.go; release-fixes-go: release.Fixes; release-stage-go: release.ReleaseStage; patch-rules-go: release.Deps; release-reads-wiring: Reads and cmd/swarm/release_reads.go; stage-gate-go: release.VersionGT; retro-reads-go: NewestTag in internal/epicguard/newest.go; the epics this one waits on (foundation-exit, port-release-gates): this epic is planned ahead of them, so every story waits until they land
touches: [internal/release/origintag.go, internal/release/origintag_test.go, internal/release/due.go:tag read, internal/release/due_test.go:origin tag cases, internal/release/fixes.go:walk start, internal/release/stage.go:walk start, internal/release/version.go:newest tag pick, internal/epicguard/newest.go:NewestTag, internal/next/stage.go:StageDue tag read, internal/next/release.go:origin commit, cmd/swarm/next.go:origin tag read, cmd/swarm/release_reads.go:origin tags, tests/next_fixture.sh:release_repo tag push, tests/diff_fixtures_next.sh:origin tag fixtures, scripts/allow/stage-2/next-origin-tags.md, docs/reference-lead.md:release and stage steps, docs/method.md:release step]
estimate_lines: 300
easy: false
---

# next reads the release tag from origin, as the release gate does

Needs next-switch (cmd/swarm/next.go's wiring), next-stage-go (StageDue in internal/next/stage.go), next-release-go (the release arm's ReleaseDue call in internal/next/release.go), release-stage-switch (ReleaseDue, internal/release/due.go), release-fixes-go (Fixes), release-stage-go (ReleaseStage), patch-rules-go and release-reads-wiring (Deps and Reads, cmd/swarm/release_reads.go), and stage-gate-go and retro-reads-go (VersionGT; NewestTag in internal/epicguard/newest.go). Folded from the v0.31.0 retro (HLD:327, P7). merge --release reads origin's tag by its peeled commit (release_tag, bin/lib/merge.sh:3867-3880). next reads local tags in two places: ReleaseDue's check of refs/tags/v<ver> (bash release_due, board.sh:1446-1456) and the stage step's newest tag merged into origin/<base> (StageDue over NewestTag, board.sh:1951). So a local-only tag counts (#745), and next can offer a patch the gate refuses (#974).
- One read in internal/release: `git ls-remote origin refs/tags/v*` through iface.Repo, each tag's peeled ^{} commit taken over the tag object's, as release_tag takes it. The bound is an argument (release imports no reportwindow): the report's deadline when there is one, else 10 s, a constant well under lead-stop's 45 s budget.
- The answer is kept through iface.Store, keyed on the origin URL and origin/<base>'s SHA, for at most 300 s (NON_FIX_RETRY's age, board.sh:766). release.yml tags the bump commit at publish without moving the base (release.yml:162,190), so the age, not the SHA, lets a new tag show. A failed read is never kept.
- ReleaseDue takes origin's commit for v<ver>: it must be an ancestor of origin/<base>, and the count, Fixes and ReleaseStage walk from that commit, never from a local ref. No local tag ref is written.
- StageDue takes the highest origin tag whose commit is on origin/<base> (one ancestry read per tag at or above v<P>, highest first, stopping at the first). If NewestTag holds the only copy of the v<x.y.z> name and highest-pick rule, it moves to internal/release/version.go beside VersionGT and NewestTag calls it: one copy.
- On a failed read, next and _step offer no release or stage step from origin's tags, and next names the read on the existing release-held: line, as merge's gate refuses (contradictions, user).
- tests/next_fixture.sh's release_repo pushes its tags (`git push origin --tags`, :85), so ordinary release fixtures keep their step; the deliberate local-only cases are new fixtures.
A Go test and fixtures fail on the old behaviour; scripts/allow/stage-2/next-origin-tags.md names each changed line. risk high: it changes internal/release, and the user merges it.

**Done when:**
- (1) Fixtures in tests/diff_fixtures_next.sh, each through next and _step: a local-only v<P> gives no stage step and the same tag on origin gives it; a local-only v<plugin version> with commits since gives no release step and the same tag on origin gives it; an annotated tag on origin counts; a higher origin tag off the base does not count; a local and an origin tag of one name on different commits count from origin's commit. On a worktree copy without .git with the change removed, the local-only fixtures print the step; the PR quotes both.
- (2) A warm-cache fixture: a tag added on origin without moving the base shows once the kept answer is over 300 s old, a deleted one goes the same way, and a failed read is read again on the next call.
- (3) An internal/release Go test covers a lightweight and an annotated tag, none, a failed read with no answer kept, and the bound passed in; a cmd/swarm test shows next and _step hand the real repo to the read.
- (4) On a failed read, next prints no release or stage step and a release-held: line naming it, and _step prints no release or stage step.
- (5) tests/next_release_test.sh, tests/next_test.sh, tests/diff_fixtures_release_stage.sh's fixtures and tests/lead_stop_test.sh pass, and tests/diff_run.sh --base <base> HEAD differs only on the lines scripts/allow/stage-2/next-origin-tags.md names.
- (6) docs/reference-lead.md and docs/method.md say the release and stage steps read origin's tags.
- (7) go test ./..., the layer checks (internal/layers) and scripts/select-tests.sh --run pass.
