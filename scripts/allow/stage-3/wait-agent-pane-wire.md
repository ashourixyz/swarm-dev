---
story: wait-agent-pane-wire
kind: stage
---

# A pane's stop is read by the binary, which waits on the herdr it starts

pane_check and stop_kind (bin/lib/agents.sh) now run the binary's _pane-check and _stop-kind entries, which read herdr themselves.
In bash the agent list was `herdr agent list | list_field`, and stop_kind's pane read `pane_text | pane_stop`: each the older half of a pipe.
bash waited on the reader, never on herdr, so the differential run took each herdr for a background job of its own, a step labelled by the shim or the arm.
The binary waits on the herdr it starts, so the same calls are on the foreground path now, in the same places (wait's in wait_*, pane_stop*; tell's `_api-stopped` in tell_*).
The calls are the same, in the same order; only where the run places these ones changes.

## pane_stop calls:fg

```diff
 herdr agent wait w:7 --timeout \<ms\>
 herdr agent read w:7 --source recent-unwrapped
+herdr agent list
```

## pane_stop calls:[bash <run>/meta/shims/herdr agent list] herdr agent list #2

```diff
-herdr agent list
```

## pane_stop_denied calls:fg

```diff
 herdr agent wait w:7 --timeout \<ms\>
 herdr agent read w:7 --source recent-unwrapped
+herdr agent list
```

## pane_stop_denied calls:[bash <run>/meta/shims/herdr agent list] herdr agent list #2

```diff
-herdr agent list
```

## pane_stop_idle calls:fg

```diff
 herdr agent read w:7 --source recent-unwrapped
+herdr agent list
```

## pane_stop_idle calls:[bash <run>/meta/shims/herdr agent list] herdr agent list #2

```diff
-herdr agent list
```

## pane_stop_working calls:fg

```diff
 herdr agent wait w:7 --timeout \<ms\>
 herdr agent read w:7 --source recent-unwrapped
+herdr agent list
```

## pane_stop_working calls:[bash <run>/meta/shims/herdr agent list] herdr agent list #2

```diff
-herdr agent list
```

## tell_delivered calls:fg

```diff
 herdr agent list
+herdr agent read w:9 --source recent-unwrapped
```

## tell_delivered calls:[background calls (FX_STEPS=one)] herdr agent list

```diff
^
+herdr agent list
+herdr agent list
+herdr agent get w:9
+herdr agent prompt w:9 $'From the conductor:\n\nFix the flaky test: seed 1234567890123456789 failed.' --wait --until working --until blocked --timeout 5000
```

## tell_delivered calls:[background calls (FX_STEPS=one)] herdr agent read w:9 --source recent-unwrapped

```diff
-herdr agent read w:9 --source recent-unwrapped
-herdr agent list
-herdr agent list
-herdr agent get w:9
-herdr agent prompt w:9 $'From the conductor:\n\nFix the flaky test: seed 1234567890123456789 failed.' --wait --until working --until blocked --timeout 5000
```

## tell_queued calls:fg

```diff
 herdr agent list
+herdr agent read w:9 --source recent-unwrapped
```

## tell_queued calls:[bash <tree>/bin/swarm.sh _api-stopped b1 w:9] herdr agent read w:9 --source recent-unwrapped

```diff
-herdr agent read w:9 --source recent-unwrapped
```

## wait_api_goal calls:fg

```diff
 herdr agent wait w:7 --timeout \<ms\>
 herdr agent read w:7 --source recent-unwrapped
+herdr agent list
```

## wait_api_goal calls:[bash <run>/meta/shims/herdr agent list] herdr agent list #2

```diff
-herdr agent list
```

## wait_api_stuck calls:fg

```diff
 herdr agent wait w:7 --timeout \<ms\>
 herdr agent read w:7 --source recent-unwrapped
+herdr agent list
 herdr agent prompt w:7 Your\ last\ turn\ stopped\ on\ an\ API\ error\;\ carry\ on\ where\ you\ stopped.
 herdr agent wait w:7 --timeout \<ms\>
 herdr agent read w:7 --source recent-unwrapped
+herdr agent list
 herdr agent prompt w:7 Your\ last\ turn\ stopped\ on\ an\ API\ error\;\ carry\ on\ where\ you\ stopped.
 herdr agent wait w:7 --timeout \<ms\>
 herdr agent read w:7 --source recent-unwrapped
+herdr agent list
 herdr agent prompt w:7 Your\ last\ turn\ stopped\ on\ an\ API\ error\;\ carry\ on\ where\ you\ stopped.
 herdr agent wait w:7 --timeout \<ms\>
 herdr agent read w:7 --source recent-unwrapped
+herdr agent list
```

## wait_api_stuck calls:[bash <run>/meta/shims/herdr agent list] herdr agent list #2

```diff
-herdr agent list
```

## wait_api_stuck calls:[bash <run>/meta/shims/herdr agent list] herdr agent list #3

```diff
-herdr agent list
```

## wait_api_stuck calls:[bash <run>/meta/shims/herdr agent list] herdr agent list #4

```diff
-herdr agent list
```

## wait_api_stuck calls:[bash <run>/meta/shims/herdr agent list] herdr agent list #5

```diff
-herdr agent list
```

## wait_model_error calls:fg

```diff
 herdr agent wait w:7 --timeout \<ms\>
 herdr agent read w:7 --source recent-unwrapped
+herdr agent list
```

## wait_model_error calls:[bash <run>/meta/shims/herdr agent list] herdr agent list #2

```diff
-herdr agent list
```
