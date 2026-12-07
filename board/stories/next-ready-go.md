---
kind: code
status: blocked
epic: port-next
port: true
depends_on: [graph-go, board-lists-go, hld-plan-go, foundation-exit, port-release-gates]
needs: graph-go: OpenItem and OpenDeps; board-lists-go: StoryDeps and FMList; hld-plan-go: hld_resuming; the epics this one waits on (foundation-exit, port-release-gates): this epic is planned ahead of them, so every story waits until they land
touches: [internal/next/doc.go, internal/next/ready.go, internal/next/ready_test.go, internal/next/testdata/ready/, scripts/test-map.tsv:internal/next row]
estimate_lines: 260
easy: false
---

# Go that nothing runs yet: which stories and epics next can build or plan

Needs graph-go (OpenItem, OpenDeps), board-lists-go (StoryDeps, FMList) and hld-plan-go (hld_resuming). New rules package internal/next with its doc.go (every file of it is next's, from bin/lib/board.sh:502-1445 and bin/lib/merge.sh:1913-2070), ready.go rule for rule: BuildableStory (board.sh:879: the agent kinds come in as the frame's AGENT_KINDS list), OneOffStarted (:888), BoardReady (merge.sh:1913, plain, --review and --started), PlannableEpics and PlannableEpic (board.sh:1358-1378), UnblockedEpic (:1379), EpicHoldingDeps (:1417), DepHolds (:1430) and EpicReadyStory (:975). The boardstate reads (EpicBuilt, EpicHasStories, EpicStories, RepoDir, WorktreeFor) come in as funcs in ReadyDeps, so this waits on no story here. OneOffStarted takes WorktreeFor as one of them. Unexported names start with ready. Go testdata records the bash's outputs on a fixture board.

**Done when:**
- (1) The Go test passes, each want as the bash gave it: a ready story of an agent kind and of kind lead, with no epic, in an active and in a later epic; a one-off with and without its worktree; board_ready's three modes; a plannable epic held by an open dependency, by its parent, by an after-only dependency and by a resuming HLD; a later epic unblocked, asked and with stories.
- (2) On a worktree copy without .git, it goes red when DepHolds counts a done story as open, and when BoardReady --started drops started one-offs. The PR quotes the FAIL lines.
- (3) go test ./..., the layer checks (internal/layers) and scripts/select-tests.sh --run pass.
