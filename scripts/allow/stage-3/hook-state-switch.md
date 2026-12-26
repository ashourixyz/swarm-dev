---
story: hook-state-switch
kind: stage
---

# agent-state reports nothing with no binary or a stale one

hooks/agent-state.sh runs the swarm binary's `_agent-idle` for every state, and its own sh path (python3, sed, find, awk, mv and rm) is gone.
With no binary, or a stale one with no `_agent-idle`, the hook used to fall through to that path and report.
Now it reports nothing and exits 0, as the port-hooks epic decided (Decided by the lead, 2026-12-07).

- hook_idle_no_binary and hook_idle_stale: the hook's background herdr call, the idle report, is gone.
  Each still prints nothing, exits 0 and writes no file.

## hook_idle_no_binary calls:[bash <run>/meta/shims/herdr pane report-agent --source swarm --agent claude --state idle --seq <seq> --agent-session-id sess-1 w1:p1 -- claude --resume sess-1 --name builder a] herdr pane report-agent --source swarm --agent claude --state idle --seq <seq> --agent-session-id sess-1 w1:p1 -- claude --resume sess-1 --name builder\ a

```diff
-herdr pane report-agent --source swarm --agent claude --state idle --seq <seq> --agent-session-id sess-1 w1:p1 -- claude --resume sess-1 --name builder\ a
```

## hook_idle_stale calls:[bash <run>/meta/shims/herdr pane report-agent --source swarm --agent claude --state idle --seq <seq> --agent-session-id sess-1 w1:p1 -- claude --resume sess-1 --name builder a] herdr pane report-agent --source swarm --agent claude --state idle --seq <seq> --agent-session-id sess-1 w1:p1 -- claude --resume sess-1 --name builder\ a

```diff
-herdr pane report-agent --source swarm --agent claude --state idle --seq <seq> --agent-session-id sess-1 w1:p1 -- claude --resume sess-1 --name builder\ a
```
