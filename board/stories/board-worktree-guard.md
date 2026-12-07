---
kind: code
status: blocked
epic: port-story
fix: true
depends_on: [story-port, readers-exit, port-agent-starts]
needs: story-port: the Go story entry. iface.Repo is on main.; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [internal/story/worktree_guard.go, internal/story/worktree_guard_test.go, cmd/swarm/story.go:board worktree check, board/stories/board-worktree-guard.md, board/epics/port-frame.md:Constraints, tests/board_worktree_guard_test.sh, scripts/allow/stage-3/board-worktree-guard.md, docs/reference-building.md:board worktree refusal]
estimate_lines: 160
easy: false
---

# swarm.sh story refuses a project that is a _board-* worktree, naming the main checkout

Needs story-port: the Go story entry, where the check sits. The story file is rewritten (P7): epic port-story, fix: true, Go touches, no 'Python rewrite' text, and the Done when below if the user agrees (contradictions). Before anything is read: when the frame's project is a linked worktree under <repo>-wt/ named _board-*, refuse, naming its main checkout (git rev-parse --git-common-dir through iface.Repo, bounded). #739's stale read comes from SWARM_PROJECT naming such a worktree, which find_project takes as given (bin/swarm.sh:373-376); a cwd inside one already resolves to the main checkout (:377-386). The title's other board-reading commands get the check when find_project moves: add a Constraints line to board/epics/port-frame.md saying so, naming them, so the rest of the story outlives this file. Its allow-list entry names the refusal's lines (P14).

**Done when:**
- (1) story --strict with SWARM_PROJECT naming a fixture _board-x worktree is refused, naming the main checkout; from the main checkout it runs. tests/board_worktree_guard_test.sh shows both and goes red on the tree before this story (shown on a worktree copy, quoted in the PR). (2) scripts/allow/stage-3/board-worktree-guard.md names the refusal's exact lines, and tests/diff_run.sh --base <base> <head> passes with it. (3) docs/reference-building.md says so, and board/epics/port-frame.md names the other board-reading commands. (4) scripts/select-tests.sh --run passes.
