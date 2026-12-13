---
kind: chore
status: blocked
epic: stages-and-releases
depends_on: [order-board]
needs: order-board: the re-agreed patch table in board/epics/stage3-order.md's Order section.
touches: [board/epics/port-wait-pr.md:group, board/epics/port-agent-starts.md:group, board/epics/port-release.md:group, board/epics/port-wait-agent.md:group, board/epics/port-board-writers.md:group, board/epics/port-board-pr.md:group, board/epics/port-merge-base.md:group, board/epics/port-tell.md:group, board/epics/port-reconcile.md:group, board/epics/port-merge.md:group, board/epics/port-close.md:group, board/epics/port-story.md:group, board/epics/port-review-agent.md:group]
estimate_lines: 30
easy: true
---

# Each port epic of groups 1 to 4 carries the group: line its re-agreed patch says

Needs order-board: the patch table its PR re-agrees, in board/epics/stage3-order.md's Order section. A board PR through swarm.sh board-pr that writes `group: <n>` in the front matter of each port epic of groups 1 to 4, as that table gives them (HLD:500-505 before order-board re-agrees it: 1 port-wait-pr, port-agent-starts, port-release, port-wait-agent and port-board-writers; 2 port-merge-base and port-tell; 3 port-reconcile and port-merge; 4 port-close, port-story and port-review-agent; port-board-pr where the table puts it). It changes no depends_on: the six gates' swap is in the plan's board PR. This epic carries stage: v0.48.0, so v0.48.0 is not cut until this has merged, and every port story merged after the tag is read against a base that has its group.

**Done when:**
- On the PR's tree, each port epic of groups 1 to 4 carries `group: <n>` as order-board's table says, and no other epic carries one. The PR quotes the table and each line.
- The PR quotes a cycle walk of every depends_on in board/epics and board/stories on its tree, finding no cycle.
