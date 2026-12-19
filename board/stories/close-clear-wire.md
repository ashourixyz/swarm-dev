---
kind: code
status: blocked
epic: port-close
risk: high
port: true
depends_on: [close-agent-go, close-decide-go, close-clear-go, close-unpushed-go, close-arms, close-frame-fields, base-port, state-writer-switch, readers-exit, port-agent-starts]
needs: close-agent-go: closeagent.Builds; close-decide-go: internal/closebuild; close-clear-go: internal/clearbuild; close-unpushed-go: internal/unpushed; close-arms: `_fm-gone`; close-frame-fields: the frame's fields; base-port: RepoDir; state-writer-switch: Set and state_lock; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/close_build.go, cmd/swarm/close_build_test.go, scripts/test-map.tsv:cmd/swarm/close_build.go row]
estimate_lines: 220
easy: false
---

# The binary's build checks and clear wired, and the _clear-build form, not yet registered

Needs closeagent.Builds (close-agent-go), internal/closebuild (close-decide-go), internal/clearbuild (close-clear-go), internal/unpushed (close-unpushed-go), close-arms' `_fm-gone` arm and the frame's fields (close-frame-fields). From other epics: base-port's RepoDir, state-writer-switch's Set and state lock, and worktree_for, which is internal/boardstate's WorktreeFor in Go (internal/boardstate/epic.go:237; bash's is bin/swarm.sh:487). risk high: it wires the clear that deletes branches and worktrees, and the check that keeps unpushed work. cmd/swarm/close_build.go: newCloseBuilds(f) closeagent.Builds. Resolve reads the story's repo through `_fm-gone`, bridged on a call whose stdout is a buffer, so a story a pull took off the board resolves from git's copy as bash's fm_gone does, then RepoDir and WorktreeFor; a repo not found prints bash's `nothing cleared` line (lifecycle.sh:1937). Failed and Impossible fill closebuild, with the frame's AGENT_KINDS; Unpushed and Clear take the resolved paths. runClearBuild (`_clear-build <slug> <why> <prs>`, for board.sh's merged_build and reconcile) resolves, then clears. It registers no entry (cmd/swarm/frame_test.go:169-191); close-switch registers it beside its marker.

**Done when:**
- (1) cmd/swarm tests with git and gh stubs and a stub swarm.sh: runClearBuild on a merged story; on a story whose file a commit deleted, resolving its repo from `_fm-gone`; on a repo not found (the line, nothing cleared); Resolve giving the worktree path worktree_for gives; Unpushed called with the resolved paths. (2) On a worktree copy without .git, the repo read from the board file in place of `_fm-gone`, and Clear run when the repo is not found, each go red; the PR quotes the FAIL lines. (3) go test ./... and go test ./internal/layers/ pass; gofmt -l . prints nothing.
