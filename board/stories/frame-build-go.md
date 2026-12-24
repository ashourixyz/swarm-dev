---
kind: code
status: blocked
epic: port-frame
port: true
depends_on: [retro-reads-go, story-env-go, board-worktree-guard, loop-exit]
needs: retro-reads-go: retro.MainCheckout. story-env-go: internal/agentenv's reserved-name check. board-worktree-guard: its _board-* worktree refusal in find_project.; the epics this one waits on (loop-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/frame/build.go, internal/frame/build_test.go, internal/frame/testdata/build/, docs/port/swarm-names.tsv:SWARM_PROJECT row, docs/port/swarm-names.tsv:SWARM_FORBID_PROJECT row, docs/port/swarm-names.tsv:SWARM_SLEEP_SCALE row, scripts/test-map.tsv:internal/frame row]
estimate_lines: 290
easy: false
---

# Go that nothing runs yet: the project, the forbid check, the settings and the board, found as bin/swarm.sh finds them

Needs retro-reads-go (retro.MainCheckout), story-env-go (internal/agentenv's reserved-name check) and board-worktree-guard (the _board-* worktree refusal, which it left out of find_project: see below). New rules package internal/frame (its package doc in build.go), over iface.Repo and iface.Store. Build(in BuildIn), with BuildIn holding the cwd, the environment, the plugin home, the repo and the store, gives the frame or a die line, each text exactly as bash prints it: (a) SWARM_SLEEP_SCALE through clock.Scale's error; (b) find_project (bin/swarm.sh:274-289): SWARM_PROJECT resolved as pwd -P does, or `SWARM_PROJECT <p> is not a directory`; else the nearest folder at or above cwd with .claude/swarm/config, as its main checkout or itself; else cwd's main checkout, or `not in a swarm project: ...`; (c) SWARM_FORBID_PROJECT (:291-305), the project named directly or through a worktree of it; (d) the settings through config.Parse, with its warnings and dies; (e) BOARD resolved when it exists, REPOS_DIR's default, PROJECT_IS_GIT, BOARD_IN_REPO and board_rel (:457-469); (f) agent_env's reserved names, with bash's line (:589-597). Forbid and SLEEP_SCALE are also exported alone (Refuse), for a handed frame. Only needsFrame entries call Build: version, update and the `_` helpers hooks run need no project, and stay that way. It changes no rule: a check that should reach more commands is a fix: true story of its own. Add internal/frame/build.go to the swarm-names rows of each SWARM_ name it reads.

Re-read (2026-12-24, reread-port-frame, main dba9f730f): board-worktree-guard (#2590) left find_project as it was. main_checkout, find_project and the forbid block are unchanged since the plan. Its refusal is internal/story's WorktreeGuard (internal/story/worktree_guard.go:24), which the story entry alone runs (cmd/swarm/story.go:91). So Build carries find_project with no _board-* refusal, and the story entry keeps its call. The epic's Constraints line from #2590 wants the frame to refuse such a SWARM_PROJECT for every command that reads the board. That changes what those commands do, so it is not in this story, which changes no rule (see the epic's Re-read). (f) is now one `_reserved-env` run over all of agent_env's names, made only when agent_env is set (story-env-go; internal/agentenv's Lists.Reserved, cmd/swarm/story_env.go:92). Its die line is unchanged.

**Done when:**
- (1) go test ./internal/frame/ has a case for each die line and each derived value: board at the root, in a subdir and outside the repo; a worktree and its main checkout; SWARM_PROJECT a worktree of the forbidden checkout; Refuse on a forbidden project and a bad scale. (2) The PR body shows, for each case, the base's frame as `swarm.sh wrapper-fixture` prints it, or its die line, beside Build's. (3) On a worktree copy without .git, a case goes red with the worktree form of the forbid check dropped, with SWARM_PROJECT not resolved, and with BOARD_IN_REPO inverted; the PR quotes the FAIL lines. (4) The layer checks, go test ./... and tests/port_swarm_names_test.sh pass.
- (1)'s cases include SWARM_PROJECT naming a `<repo>-wt/_board-x` worktree: Build gives that worktree's frame, as `swarm.sh wrapper-fixture` does at the base, and refuses nothing.
