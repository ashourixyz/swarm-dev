---
kind: code
status: ready
epic: hold-reasons
fix: true
touches: [internal/leadqueue/board.go:NewBoard, internal/leadqueue/board.go:MergeCosts, internal/leadqueue/board.go:CostsMoney, internal/leadqueue/board_test.go:merge_costs read, internal/leadqueue/waits.go:waitsBoard, internal/leadqueue/waits.go:WaitsInput, internal/leadqueue/waits.go:waitsState.step review entry, internal/leadqueue/waits_test.go:merge_costs cases, internal/sections/flow_lead_queue.go:flowLeadQueue, tests/diff_fixtures_flow_lead_queue.sh:fx_flow_lead_queue_costs_on, scripts/allow/stage-3/lead-queue-merge-costs.md, docs/reference-logs.md:lead_queue section entry, docs/reference-merging.md:§ Merging merge_costs paragraph]
estimate_lines: 200
easy: false
---

# flow's lead_queue stops counting a costs: money PR as the user's under merge_costs = on

internal/leadqueue's Board reads merge_costs from the config as it reads merge (board.go:91), and WaitsInput gains it. The board's costs read tells three answers apart: none; a money value read from the story's text (any value but empty or none); and unknown, a story neither the board nor git has (StoryText's ok false, not an epic, board.go:355-363), which CostsMoney counts as money today, failing closed. Under merge = agent a review enters a wait (waits.go:285-290, in waitsState.step) for a money value unless merge_costs is on, as costs_lifted reads it (bin/lib/board.sh:880-884). It enters one for an unknown story whatever merge_costs says. merge_costs lifts only a readable money value, as merge never lifts a hold it could not read (bin/lib/merge.sh:512, bin/lib/board.sh:853-855). merge = human changes nothing. A read that fails is an error, as today. internal/sections/flow_lead_queue.go passes the value (:57). The recording in testdata/waits.json has no merge_costs (the Python never read it), so the new cases are Go table cases beside it. New fixture fx_flow_lead_queue_costs_on: lead_queue_scene with merge_costs = on, so mu's 90-minute wait goes, plus a review of a story no file or commit has, whose wait stays. Its hunk goes in scripts/allow/stage-3/lead-queue-merge-costs.md. Docs: the lead_queue entry in docs/reference-logs.md:1220, and one new line in docs/reference-merging.md's merge_costs paragraph after the sentence that starts 'With it on, the rest of the swarm stops counting' (:132). It says flow's lead_queue no longer counts such a PR's wait, but still counts one whose story it cannot read. It is a new sentence, not a longer list. merge-costs-review-pane shares that touches part, so the two build one after the other. wait --lead's UserMerges (internal/prqueue/stops.go) is lead-loop's. The draft epic the-lead-hands-work-off adds internal/leadqueue/bottleneck.go, another file.

**Done when:**
- (1) Go tests in internal/leadqueue: under merge = agent, a review of a story with a readable money value opens no wait with merge_costs = on, and opens one with it off or unset. A review of an unknown story opens one with merge_costs on, off and unset. A story whose costs: is none opens none. Under merge = human each opens what it opens today. The Board reads merge_costs on, off, unset and a later line winning.
- (2) `tests/diff_run.sh --base` passes with only the entry's hunks; fx_flow_lead_queue and fx_flow_lead_queue_body show no difference.
- (3) On a worktree copy without .git, removing the merge_costs check from waits.go turns (1) red, and so does lifting the unknown story too; the PR quotes the FAIL lines.
