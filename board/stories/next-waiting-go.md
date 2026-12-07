---
kind: code
status: blocked
epic: port-next
port: true
depends_on: [graph-go, epic-ticket-go, hld-plan-go, board-lists-go, foundation-exit, port-release-gates]
needs: graph-go: BlockedWhy; epic-ticket-go: draft_lead_why; hld-plan-go: hld_due; board-lists-go: SlugList; the epics this one waits on (foundation-exit, port-release-gates): this epic is planned ahead of them, so every story waits until they land
touches: [internal/next/waiting.go, internal/next/waiting_test.go, internal/next/testdata/waiting/]
estimate_lines: 260
easy: false
---

# Go that nothing runs yet: what waits on the user, for next's gate step

Needs graph-go (BlockedWhy), epic-ticket-go (draft_lead_why), hld-plan-go (hld_due) and board-lists-go (SlugList). Adds internal/next/waiting.go: WaitingOnUser, rule for rule from bin/lib/board.sh:2837-2898: the story rows (lead kinds, blocked with its why, later, kept, review through merge_rows), the epic rows (later with its unasked plan and today's agreed:, staged, draft with the lead's why, review), the stage PR rows and the HLD rows. Today is clock.Today, the local date. merge_rows (with protected_holds; next-arms' `rows` kind, one read for all rows), StagedDraft, StageWorktrees, HLDBlocked, HLDPROpen, EpicHasStories and IsEscalated come in as funcs. No planned story ports it; next's gate step needs it, and status (bin/lib/merge.sh:4662) and lifecycle.sh:3169 call it. Unexported names start with wait. Go testdata records the bash's outputs.

**Done when:**
- (1) The Go test passes, each want as the bash gave it: one row of each kind, a later epic agreed today on a board in and out of the repo, a declined unasked plan, and the holds read once for many review rows.
- (2) On a worktree copy without .git, it goes red when the agreed-today check reads the UTC date, and when the holds are read per row. The PR quotes the FAIL lines.
- (3) go test ./..., the layer checks (internal/layers) and scripts/select-tests.sh --run pass.
