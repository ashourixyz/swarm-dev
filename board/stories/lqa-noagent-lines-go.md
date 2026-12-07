---
kind: code
status: blocked
epic: port-lead-queue-agents
port: true
depends_on: [next-story-reads-go, foundation-exit, port-lead-queue-prs]
needs: next-story-reads-go: boardstate.StoryPRs for each story's prs: value; the epics this one waits on (foundation-exit, port-lead-queue-prs): this epic is planned ahead of them, so every story waits until they land
touches: [internal/noagent/lines.go, internal/noagent/lines_test.go, internal/noagent/testdata/lines/]
estimate_lines: 300
easy: false
---

# Go that nothing runs yet: the no-agent:, no-review: and step-up failed: lines

Needs next-story-reads-go: boardstate.StoryPRs for each story's prs: value. lines.go in internal/noagent, rule for rule from bin/lib/lifecycle.sh: stories_fm's one pass over the board (:5049-5098, an unreadable file named on stderr and a failure), no_agent_lines (:5182-5269, with and without record, exit 2 when it could not check) and no_review_line (:4995-5029). The events folds, the exit and its helpers, the busy and step-up readers, build_exists, the upgrade holder, the poll's herdr list and ok flag, own panes, AGENT_KINDS, the merge setting, the ps list, the event append and the review restart (lqa-starts' kind) come in as funcs and values in its Deps, so it builds without lqa-noagent-events-go and lqa-noagent-exit-go; the switch wires them. Agent names through internal/report's AgentName (on main). These files build without doc.go. Unexported names start with lines. Go testdata records the bash's outputs.

**Done when:**
- (1) The Go test passes, each want as the bash printed it, on: a ready and a review story with no agent; a builder listed; review-<slug> listed; a lead, held, escalated, kept and costs money story left out; merge = human with and without a grant, before and after the handover close; a marker with and without a pane under the builder's name; an upgrade over the story's epic and another; a story never started; record writing the no-agent event and calling the restart; the list, its parse and ps failing (exit 2). (2) On a worktree copy without .git it goes red when record is ignored, when a handed-over story keeps its no-agent: line, and when no-review: comes before a story's no-agent: line; the PR quotes the FAIL lines. (3) go test ./internal/layers/ and go test ./... pass.
