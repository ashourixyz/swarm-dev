---
story: wait-ends-on-finished-builder
kind: fix
---

# A plain wait asks whether the turn is over

On each poll of a busy session, a plain `swarm.sh wait <agent>` now reads herdr's agent list once more, for whether the agent's turn is over.
It skips that read in the slice after its own resume.
What the wait prints, its exit code and the files it writes are the same in these fixtures, as none of them has a finished builder.

## wait_api_goal calls:fg

```diff
^
+herdr agent list
```

```diff
 herdr agent wait w:7 --timeout \<ms\>
+herdr agent list
```

## wait_busy_timeout calls:fg

```diff
^
+herdr agent list
```

```diff
 herdr agent wait w:7 --timeout \<ms\>
+herdr agent list
```

## wait_quiet calls:fg

```diff
^
+herdr agent list
```

```diff
 herdr agent wait w:7 --timeout \<ms\>
+herdr agent list
```

## pane_stop_working calls:fg

```diff
^
+herdr agent list
```

```diff
 herdr agent wait w:7 --timeout \<ms\>
+herdr agent list
```

## wait_api_stuck calls:fg

```diff
^
+herdr agent list
```

```diff
 herdr agent list
 herdr agent wait w:7 --timeout \<ms\>
+herdr agent list
```

```diff
 herdr agent list
 herdr agent read w:7 --source recent-unwrapped
 herdr agent prompt w:7 Your\ last\ turn\ stopped\ on\ an\ API\ error\;\ carry\ on\ where\ you\ stopped.
 herdr agent wait w:7 --timeout \<ms\>
+herdr agent list
```

```diff
 herdr agent list
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
 herdr agent list
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
 herdr agent prompt w:7 Your\ last\ turn\ stopped\ on\ an\ API\ error\;\ carry\ on\ where\ you\ stopped.
 herdr agent wait w:7 --timeout \<ms\>
+herdr agent list
```

```diff
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
 herdr agent prompt w:7 Your\ last\ turn\ stopped\ on\ an\ API\ error\;\ carry\ on\ where\ you\ stopped.
 herdr agent wait w:7 --timeout \<ms\>
 herdr agent list
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
 herdr agent list
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
 herdr agent prompt w:7 Your\ last\ turn\ stopped\ on\ an\ API\ error\;\ carry\ on\ where\ you\ stopped.
 herdr agent wait w:7 --timeout \<ms\>
+herdr agent list
```

## wait_model_error calls:fg

```diff
^
+herdr agent list
```

```diff
 herdr agent wait w:7 --timeout \<ms\>
+herdr agent list
```

## wait_usage_dialog calls:fg

```diff
^
+herdr agent list
```

```diff
 herdr agent wait w:7 --timeout \<ms\>
+herdr agent list
```

## pane_stop calls:fg

```diff
^
+herdr agent list
```

```diff
 herdr agent wait w:7 --timeout \<ms\>
+herdr agent list
```

## pane_stop_denied calls:fg

```diff
^
+herdr agent list
```

```diff
 herdr agent wait w:7 --timeout \<ms\>
+herdr agent list
```

## wait_body calls:fg

```diff
 gh pr list -R https://github.com/o/r --head story/s --state all --json state -q \[.\[\]\ \|\ select\(.state\ \!=\ \"CLOSED\"\)\]\ \|\ length
 herdr agent list
+herdr agent list
```

```diff
 herdr agent wait w:7 --timeout \<ms\>
+herdr agent list
```
