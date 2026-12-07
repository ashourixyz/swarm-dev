---
story: lead-pr-merge-route
pr: 1416
kind: fix
---

# merge --lead gives a PR outside any story a merge route for the lead

swarm.sh's usage gains one line for `swarm.sh merge --lead [--head <sha>] <pr-url>`, the new route for a
green PR the lead opened that no story or epic lists. No other fixture runs merge with --lead or with a
bad flag, so usage is the one fixture whose output changes.

## usage stdout

```diff
 #   swarm.sh merge [--board|--release [--upgrade]] [--head <sha>] <pr-url>  merge a green PR in review with its head pinned, wait for CI on the merge commit, then reconcile; with merge = agent, by any route, held for the user when a story listing it, or one it stacks on, has costs: money (or any value but none), and a story PR held for the user when it changes .claude/, .github/, hooks/ or a root Makefile, or in this plugin's own repo internal/guard/, internal/merge/, internal/release/, internal/agentenv/, internal/layers/ or .claude-plugin/ (the user merges it by hand); --board: a board-only PR; --release: a PR into the project's base that changes only the version in .claude-plugin/plugin.json, no reconcile; with merge = human, a story or board PR only under an agreed HLD that grants merge, and even then held for the user when it has costs: money; --release only when at least one story merged since the last tag and every one of them is under an HLD that grants release; a story or --board PR that sets an epic active with no ticket (agreed:, parent:, an HLD granting epics, or lead_epics = on), or above the stage origin's base allows (its newest v-tag below the minor before the stage, and no epic of that stage active there), is refused (a story PR's epics are read only with lead_epics = off); under either merge mode, a story or --board PR whose own merge of the base dropped a line of the base that its head has not put back (dropped-lines, on the pinned head) is held for the user, as is one whose merges cannot be checked, and one whose head moved on GitHub meanwhile is refused for a new review
+#   swarm.sh merge --lead [--head <sha>] <pr-url>           merge a green PR the lead opened that no story or epic lists, under merge = agent alone, as the lead's own: held as a story PR is for a protected path and dropped base lines, and as a board PR is for a costs: line; refused when it is on a story/<slug> branch, or when its base has code its head lacks; it waits for CI on the merge commit, with no reconcile
```
