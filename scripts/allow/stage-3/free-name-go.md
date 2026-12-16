---
story: free-name-go
kind: stage
---

# read_state's herdr list is a call the binary waits on

read_state (bin/lib/agents.sh) now runs the binary's _read-state entry, which reads herdr's agent list itself for an agent no Claude session answers for (codex, or none recorded).
In bash that list was `herdr agent list | list_field`, the older half of a pipe: bash waited on list_field, never on herdr, so the differential run took herdr for a background job of its own, a step labelled by the shim.
The binary waits on the herdr it starts, so the same call is on the foreground path now, in the same place among wait's calls (wait_blocked_timeout, herdr_events_busy).
The calls are the same; only where the run places this one changes.

## wait_blocked_timeout calls:fg

```diff
 herdr agent wait w:7 --timeout \<ms\>
+herdr agent list
 herdr pane process-info --pane w:7
```

## wait_blocked_timeout calls:[bash <run>/meta/shims/herdr agent list] herdr agent list #2

```diff
-herdr agent list
```

## herdr_events_busy calls:fg

```diff
^
+herdr agent list
```

## herdr_events_busy calls:[bash <run>/meta/shims/herdr agent list] herdr agent list #2

```diff
-herdr agent list
```
