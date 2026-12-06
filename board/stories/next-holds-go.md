---
kind: code
status: blocked
epic: port-next
port: true
depends_on: [graph-go, board-lists-go, foundation-exit, port-release-gates]
needs: graph-go: LeadBlocked and OpenDeps; board-lists-go: StoryDeps; the epics this one waits on (foundation-exit, port-release-gates): this epic is planned ahead of them, so every story waits until they land
touches: [internal/next/holds.go, internal/next/holds_test.go, internal/next/testdata/holds/]
estimate_lines: 280
easy: false
---

# Go that nothing runs yet: the lead holds, and the agent work an epic has left

Needs graph-go (LeadBlocked, OpenDeps) and board-lists-go (StoryDeps). Adds internal/next/holds.go, rule for rule from bin/lib/board.sh:1182-1357: BlockingLeads (its `also: lead <slug> blocks ...` lines), ByHandBlocked, LeadHeld, ReopenedReady, AgentWorkLeft (with count), FixMainOwner (the story's last ok event's pane, the state dir's pane-name lines, the conductor's epic), NoteGroup, ReviewAgentOwns (CFG_merge, kept:), MergeRefused (eventsoutcome's outcome rule) and EpicHeld. OneOffStarted, IsEscalated, LastEvent, StoryPRs, CostsTag, conduct_epic and no_agent_granted come in as funcs in HoldsDeps, so this waits on no story here. no_agent_granted is next-arms' `holds` kind. The one Go copy conductor-note-port takes agent_work_left and note_group from. group_of is not here: only merge's notes use it (bin/lib/merge.sh:2110,2186,2283), and it stays bash. Unexported names start with hold. Go testdata records the bash's outputs.

**Done when:**
- (1) The Go test passes, each want as the bash gave it: a lead story blocking agent stories, one in a later epic, a by-hand block; agent work left as ready, reopened, blocked behind a lead and in review owned and not owned (merge = agent, a grant, costs, a refused merge, kept:); a fix-main owned by a conductor and by none; the count form.
- (2) On a worktree copy without .git, it goes red when LeadHeld loops on a cycle, when a reopened story counts as work left and when MergeRefused ignores a later review ok. The PR quotes the FAIL lines.
- (3) go test ./..., the layer checks (internal/layers) and scripts/select-tests.sh --run pass.
