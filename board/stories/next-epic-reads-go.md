---
kind: code
status: blocked
epic: port-next
port: true
depends_on: [graph-go, foundation-exit, port-release-gates]
needs: graph-go: EpicPlanned and the finished history EpicBuilt calls; the epics this one waits on (foundation-exit, port-release-gates): this epic is planned ahead of them, so every story waits until they land
touches: [internal/boardstate/doc.go, internal/boardstate/epic.go, internal/boardstate/epic_test.go, internal/boardstate/epic_compare_test.go, internal/boardstate/testdata/epic/, docs/port/tests.tsv:boardstate epic_compare row, scripts/test-map.tsv:internal/boardstate row]
estimate_lines: 280
easy: false
---

# Go that nothing runs yet: the epic, worktree and report reads next shares with bash, with a test that compares them

Needs graph-go: EpicPlanned and its finished history, which EpicBuilt calls. New rules package internal/boardstate with its doc.go. It is the one Go copy that other epics' stories wait on: ready-tell-go's epic_built and epic_has_stories, finish-drop-go's and unblock-go's worktree_for, finish-drop-go's hld_pr_open, conductor-note-port's conductor_report. Rule for rule: EpicStories (bin/lib/board.sh:281), EpicHasStories (:301), EpicBuilt (:380), EpicReportStale (:426), HLDPROpen (:2480), WorktreeFor (bin/swarm.sh:606), RepoDir (:593: REPOS_DIR from the frame's config as bash resolves it, the project a git repo when its .git exists, each die text) and ConductorReport (bin/lib/build.sh:2551, conduct_epic taken as a func). Files through iface.Store. Their bash copies have callers across bin/lib, many in loops, so they stay as front matter's does under the HLD's exception 1 (contradictions, user): internal/boardstate/epic_compare_test.go runs each bash function beside the Go over one fixture board, as internal/release/bash_compare_test.go does, until the last bash caller is ported. Go testdata records the bash's outputs, and each compare case skips once its bash function is gone: next-switch deletes epic_report_stale, so that case then runs on the testdata alone.

**Done when:**
- (1) The Go test passes, each want as the bash gave it: an epic with no stories, one with stories in review and done, a built epic with a deleted story, a report older and newer than the last merge, a plan and a finish worktree, a repo named, empty, the project's own name, a bad name and a missing repo.
- (2) The compare test passes, and on a worktree copy without .git it goes red when bash's epic_built changes, so the two copies cannot drift, and skips the epic_report_stale case when that function is removed. The PR quotes the FAIL line.
- (3) On a worktree copy without .git, the Go test goes red when EpicBuilt counts a story in review as merged, and when RepoDir accepts a name with a slash. The PR quotes the FAIL lines.
- (4) go test ./..., the layer checks (internal/layers) and scripts/select-tests.sh --run pass.
