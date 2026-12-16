---
story: workspaces-go
pr: 2290
kind: stage
---

# The lead-agents workspace's create moves from within's step to the foreground

next_pane found or made the lead-agents workspace with herdr redefined as `within 5 herdr`, and within runs herdr in a process group of its own, so the run labelled the create's step by swarm.sh's argv.
This tree's binary runs the create itself, bounded by WORKSPACE_WAIT, in the caller's process group, so the call lands on the foreground.
The call, its arguments and its place among the other calls are the same: only its step moves.

## agent_lead_start calls:[bash <tree>/bin/swarm.sh agent t s <root>/proj code <root>/brief.md] herdr workspace create --label proj\ ·\ lead-agents --cwd <root>/proj --no-focus

```diff
-herdr workspace create --label proj\ ·\ lead-agents --cwd <root>/proj --no-focus
```

## agent_lead_start calls:fg

```diff
 herdr agent list
 herdr workspace list
+herdr workspace create --label proj\ ·\ lead-agents --cwd <root>/proj --no-focus
 herdr tab create --workspace L --cwd <root>/proj --label t --no-focus
```
