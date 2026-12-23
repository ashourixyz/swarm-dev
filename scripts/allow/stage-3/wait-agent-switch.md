---
story: wait-agent-switch
kind: stage
---

# wait runs in Go: its herdr reads are foreground calls, and a missing name gets the wait's usage line

bash's wait read herdr's agent list (`herdr agent list | list_field`) and the pane (`pane_text | _usage-limit`, `printf | cksum` over `$(pane_text)`) as the older half of a pipe, inside wait_stoppable's `( wait_body ) &` subshell.
bash waited on the pipe's reader, never on herdr, so the differential run placed each such herdr in a background step of its own, labelled by the shim or by `swarm.sh wait`.
The binary waits on each herdr it starts, so the same calls, in the same order, are on the foreground path now: the wait's in wait_*, pane_stop*'s and herdr_events*'s.
A wait with no name printed bash's `${1:?name}` line; the Go's refusal names the command's form, as its other refusals do, and still exits 1.

## herdr_events_busy calls:fg

```diff
 herdr agent list
+herdr agent list
```

## herdr_events_busy calls:[bash <run>/meta/shims/herdr agent list] herdr agent list

```diff
-herdr agent list
```

## herdr_events_close calls:fg

```diff
^
+herdr agent list
```

```diff
 herdr agent read w:7 --source recent-unwrapped
+herdr agent read w:7 --source recent-unwrapped
```

## herdr_events_close calls:[bash <run>/meta/shims/herdr agent list] herdr agent list

```diff
-herdr agent list
```

## herdr_events_close calls:[bash <tree>/bin/swarm.sh wait cx 20000] herdr agent read w:7 --source recent-unwrapped

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## herdr_events_closed calls:fg

```diff
^
+herdr agent list
```

## herdr_events_closed calls:[bash <run>/meta/shims/herdr agent list] herdr agent list

```diff
-herdr agent list
```

## herdr_events_idle calls:fg

```diff
^
+herdr agent list
```

```diff
 herdr agent read w:7 --source recent-unwrapped
+herdr agent read w:7 --source recent-unwrapped
```

## herdr_events_idle calls:[bash <run>/meta/shims/herdr agent list] herdr agent list

```diff
-herdr agent list
```

## herdr_events_idle calls:[bash <tree>/bin/swarm.sh wait cx 20000] herdr agent read w:7 --source recent-unwrapped

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## pane_stop calls:fg

```diff
^
+herdr agent list
```

```diff
 herdr agent read w:7 --source recent-unwrapped
+herdr agent read w:7 --source recent-unwrapped
```

```diff
 herdr agent read w:7 --source recent-unwrapped
 herdr agent list
+herdr agent read w:7 --source recent-unwrapped
```

## pane_stop calls:[bash <run>/meta/shims/herdr agent list] herdr agent list

```diff
-herdr agent list
```

## pane_stop calls:[bash <tree>/bin/swarm.sh wait s 60000] herdr agent read w:7 --source recent-unwrapped

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## pane_stop calls:[bash <tree>/bin/swarm.sh wait s 60000] herdr agent read w:7 --source recent-unwrapped #2

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## pane_stop_denied calls:fg

```diff
^
+herdr agent list
```

```diff
 herdr agent read w:7 --source recent-unwrapped
+herdr agent read w:7 --source recent-unwrapped
```

## pane_stop_denied calls:[bash <run>/meta/shims/herdr agent list] herdr agent list

```diff
-herdr agent list
```

## pane_stop_denied calls:[bash <tree>/bin/swarm.sh wait s 1000] herdr agent read w:7 --source recent-unwrapped

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## pane_stop_idle calls:fg

```diff
^
+herdr agent list
+herdr agent read w:7 --source recent-unwrapped
```

```diff
 herdr agent read w:7 --source recent-unwrapped
 herdr agent list
+herdr agent read w:7 --source recent-unwrapped
```

## pane_stop_idle calls:[bash <run>/meta/shims/herdr agent list] herdr agent list

```diff
-herdr agent list
```

## pane_stop_idle calls:[bash <tree>/bin/swarm.sh wait s 60000] herdr agent read w:7 --source recent-unwrapped

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## pane_stop_idle calls:[bash <tree>/bin/swarm.sh wait s 60000] herdr agent read w:7 --source recent-unwrapped #2

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## pane_stop_working calls:fg

```diff
^
+herdr agent list
```

```diff
 herdr agent read w:7 --source recent-unwrapped
+herdr agent read w:7 --source recent-unwrapped
```

## pane_stop_working calls:[bash <run>/meta/shims/herdr agent list] herdr agent list

```diff
-herdr agent list
```

## pane_stop_working calls:[bash <tree>/bin/swarm.sh wait s 1000] herdr agent read w:7 --source recent-unwrapped

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## wait_api_goal calls:fg

```diff
^
+herdr agent list
```

```diff
 herdr agent read w:7 --source recent-unwrapped
+herdr agent read w:7 --source recent-unwrapped
```

```diff
 herdr agent read w:7 --source recent-unwrapped
 herdr agent list
+herdr agent read w:7 --source recent-unwrapped
```

## wait_api_goal calls:[bash <run>/meta/shims/herdr agent list] herdr agent list

```diff
-herdr agent list
```

## wait_api_goal calls:[bash <tree>/bin/swarm.sh wait s 60000] herdr agent read w:7 --source recent-unwrapped

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## wait_api_goal calls:[bash <tree>/bin/swarm.sh wait s 60000] herdr agent read w:7 --source recent-unwrapped #2

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## wait_api_stuck calls:fg

```diff
^
+herdr agent list
```

```diff
 herdr agent list
 herdr agent wait w:7 --timeout \<ms\>
 herdr agent read w:7 --source recent-unwrapped
+herdr agent read w:7 --source recent-unwrapped
```

```diff
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
 herdr agent list
+herdr agent read w:7 --source recent-unwrapped
```

```diff
 herdr agent read w:7 --source recent-unwrapped
 herdr agent prompt w:7 Your\ last\ turn\ stopped\ on\ an\ API\ error\;\ carry\ on\ where\ you\ stopped.
 herdr agent wait w:7 --timeout \<ms\>
 herdr agent read w:7 --source recent-unwrapped
+herdr agent read w:7 --source recent-unwrapped
```

```diff
 herdr agent prompt w:7 Your\ last\ turn\ stopped\ on\ an\ API\ error\;\ carry\ on\ where\ you\ stopped.
 herdr agent wait w:7 --timeout \<ms\>
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
 herdr agent list
+herdr agent read w:7 --source recent-unwrapped
+herdr agent read w:7 --source recent-unwrapped
```

```diff
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
 herdr agent prompt w:7 Your\ last\ turn\ stopped\ on\ an\ API\ error\;\ carry\ on\ where\ you\ stopped.
 herdr agent wait w:7 --timeout \<ms\>
 herdr agent read w:7 --source recent-unwrapped
+herdr agent read w:7 --source recent-unwrapped
```

```diff
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
 herdr agent prompt w:7 Your\ last\ turn\ stopped\ on\ an\ API\ error\;\ carry\ on\ where\ you\ stopped.
 herdr agent wait w:7 --timeout \<ms\>
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
 herdr agent list
+herdr agent read w:7 --source recent-unwrapped
+herdr agent read w:7 --source recent-unwrapped
```

```diff
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
 herdr agent prompt w:7 Your\ last\ turn\ stopped\ on\ an\ API\ error\;\ carry\ on\ where\ you\ stopped.
 herdr agent wait w:7 --timeout \<ms\>
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
 herdr agent list
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
 herdr agent prompt w:7 Your\ last\ turn\ stopped\ on\ an\ API\ error\;\ carry\ on\ where\ you\ stopped.
 herdr agent wait w:7 --timeout \<ms\>
 herdr agent read w:7 --source recent-unwrapped
+herdr agent read w:7 --source recent-unwrapped
```

```diff
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
 herdr agent prompt w:7 Your\ last\ turn\ stopped\ on\ an\ API\ error\;\ carry\ on\ where\ you\ stopped.
 herdr agent wait w:7 --timeout \<ms\>
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
 herdr agent list
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
 herdr agent prompt w:7 Your\ last\ turn\ stopped\ on\ an\ API\ error\;\ carry\ on\ where\ you\ stopped.
 herdr agent wait w:7 --timeout \<ms\>
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
 herdr agent list
+herdr agent read w:7 --source recent-unwrapped
+herdr agent read w:7 --source recent-unwrapped
```

## wait_api_stuck calls:[bash <run>/meta/shims/herdr agent list] herdr agent list

```diff
-herdr agent list
```

## wait_api_stuck calls:[bash <tree>/bin/swarm.sh wait s 60000] herdr agent read w:7 --source recent-unwrapped

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## wait_api_stuck calls:[bash <tree>/bin/swarm.sh wait s 60000] herdr agent read w:7 --source recent-unwrapped #10

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## wait_api_stuck calls:[bash <tree>/bin/swarm.sh wait s 60000] herdr agent read w:7 --source recent-unwrapped #11

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## wait_api_stuck calls:[bash <tree>/bin/swarm.sh wait s 60000] herdr agent read w:7 --source recent-unwrapped #2

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## wait_api_stuck calls:[bash <tree>/bin/swarm.sh wait s 60000] herdr agent read w:7 --source recent-unwrapped #3

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## wait_api_stuck calls:[bash <tree>/bin/swarm.sh wait s 60000] herdr agent read w:7 --source recent-unwrapped #4

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## wait_api_stuck calls:[bash <tree>/bin/swarm.sh wait s 60000] herdr agent read w:7 --source recent-unwrapped #5

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## wait_api_stuck calls:[bash <tree>/bin/swarm.sh wait s 60000] herdr agent read w:7 --source recent-unwrapped #6

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## wait_api_stuck calls:[bash <tree>/bin/swarm.sh wait s 60000] herdr agent read w:7 --source recent-unwrapped #7

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## wait_api_stuck calls:[bash <tree>/bin/swarm.sh wait s 60000] herdr agent read w:7 --source recent-unwrapped #8

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## wait_api_stuck calls:[bash <tree>/bin/swarm.sh wait s 60000] herdr agent read w:7 --source recent-unwrapped #9

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## wait_auth calls:fg

```diff
^
+herdr agent list
+herdr agent read w:7 --source recent-unwrapped
```

## wait_auth calls:[bash <run>/meta/shims/herdr agent list] herdr agent list

```diff
-herdr agent list
```

## wait_auth calls:[bash <tree>/bin/swarm.sh wait s 60000] herdr agent read w:7 --source recent-unwrapped

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## wait_blocked_timeout calls:fg

```diff
^
+herdr agent list
```

## wait_blocked_timeout calls:[bash <run>/meta/shims/herdr agent list] herdr agent list

```diff
-herdr agent list
```

## wait_body calls:fg

```diff
^
+herdr agent list
+herdr agent read w:7 --source recent-unwrapped
```

```diff
 gh pr list -R https://github.com/o/r --head story/s --state all --json state -q \[.\[\]\ \|\ select\(.state\ \!=\ \"CLOSED\"\)\]\ \|\ length
+herdr agent list
```

```diff
 herdr agent wait w:7 --timeout \<ms\>
 herdr agent read w:7 --source recent-unwrapped
+herdr agent read w:7 --source recent-unwrapped
```

## wait_body calls:[bash <run>/meta/shims/herdr agent list] herdr agent list

```diff
-herdr agent list
```

## wait_body calls:[bash <run>/meta/shims/herdr agent list] herdr agent list #2

```diff
-herdr agent list
```

## wait_body calls:[bash <tree>/bin/swarm.sh wait s 1000] herdr agent read w:7 --source recent-unwrapped

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## wait_body calls:[bash <tree>/bin/swarm.sh wait s 60000] herdr agent read w:7 --source recent-unwrapped

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## wait_busy_timeout calls:fg

```diff
^
+herdr agent list
```

```diff
 herdr agent read w:7 --source recent-unwrapped
+herdr agent read w:7 --source recent-unwrapped
```

## wait_busy_timeout calls:[bash <run>/meta/shims/herdr agent list] herdr agent list

```diff
-herdr agent list
```

## wait_busy_timeout calls:[bash <tree>/bin/swarm.sh wait s 1000] herdr agent read w:7 --source recent-unwrapped

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## wait_conductor_no_report calls:fg

```diff
^
+herdr agent list
```

```diff
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
+herdr agent list
+herdr agent read w:7 --source recent-unwrapped
+herdr agent read w:7 --source recent-unwrapped
```

## wait_conductor_no_report calls:[bash <run>/meta/shims/herdr agent list] herdr agent list

```diff
-herdr agent list
```

## wait_conductor_no_report calls:[bash <run>/meta/shims/herdr agent list] herdr agent list #2

```diff
-herdr agent list
```

## wait_conductor_no_report calls:[bash <tree>/bin/swarm.sh wait conduct-e 10000] herdr agent read w:7 --source recent-unwrapped

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## wait_conductor_no_report calls:[bash <tree>/bin/swarm.sh wait conduct-e 10000] herdr agent read w:7 --source recent-unwrapped #2

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## wait_conductor_report calls:fg

```diff
^
+herdr agent list
```

```diff
 herdr agent read w:7 --source recent-unwrapped
+herdr agent read w:7 --source recent-unwrapped
```

## wait_conductor_report calls:[bash <run>/meta/shims/herdr agent list] herdr agent list

```diff
-herdr agent list
```

## wait_conductor_report calls:[bash <tree>/bin/swarm.sh wait conduct-e 60000] herdr agent read w:7 --source recent-unwrapped

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## wait_idle calls:fg

```diff
^
+herdr agent list
+herdr agent read w:7 --source recent-unwrapped
```

## wait_idle calls:[bash <run>/meta/shims/herdr agent list] herdr agent list

```diff
-herdr agent list
```

## wait_idle calls:[bash <tree>/bin/swarm.sh wait s 60000] herdr agent read w:7 --source recent-unwrapped

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## wait_idle_waiting calls:fg

```diff
^
+herdr agent list
+herdr agent read w:7 --source recent-unwrapped
```

## wait_idle_waiting calls:[bash <run>/meta/shims/herdr agent list] herdr agent list

```diff
-herdr agent list
```

## wait_idle_waiting calls:[bash <tree>/bin/swarm.sh wait --idle s 60000] herdr agent read w:7 --source recent-unwrapped

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## wait_model_error calls:fg

```diff
^
+herdr agent list
```

```diff
 herdr agent read w:7 --source recent-unwrapped
+herdr agent read w:7 --source recent-unwrapped
```

## wait_model_error calls:[bash <run>/meta/shims/herdr agent list] herdr agent list

```diff
-herdr agent list
```

## wait_model_error calls:[bash <tree>/bin/swarm.sh wait s 60000] herdr agent read w:7 --source recent-unwrapped

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## wait_no_name stderr

```diff
-<tree>/bin/lib/lifecycle.sh: line <n>: 1: name
+swarm: wait [--stall] [--idle] [--past <sha>] <name> [timeout-ms] | --until-report <name>: no agent name
```

## wait_nudge_unsent calls:fg

```diff
^
+herdr agent list
+herdr agent read w:7 --source recent-unwrapped
```

## wait_nudge_unsent calls:[bash <run>/meta/shims/herdr agent list] herdr agent list

```diff
-herdr agent list
```

## wait_nudge_unsent calls:[bash <tree>/bin/swarm.sh wait s 60000] herdr agent read w:7 --source recent-unwrapped

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## wait_nudged calls:fg

```diff
^
+herdr agent list
+herdr agent read w:7 --source recent-unwrapped
```

```diff
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
 gh pr list -R https://github.com/o/r --head story/s --state all --json state -q \[.\[\]\ \|\ select\(.state\ \!=\ \"CLOSED\"\)\]\ \|\ length
 herdr agent prompt w:7 From\ swarm:\ you\ are\ idle\ and\ story/s\ has\ no\ PR.\ Carry\ on\ from\ where\ you\ stopped\ and\ finish\ the\ story\,\ or\ say\ what\ blocks\ you.
 herdr agent wait w:7 --timeout \<ms\>
 herdr agent read w:7 --source recent-unwrapped
-gh pr list -R https://github.com/o/r --head story/s --state all --json state -q \[.\[\]\ \|\ select\(.state\ \!=\ \"CLOSED\"\)\]\ \|\ length
-herdr agent prompt w:7 From\ swarm:\ you\ are\ idle\ and\ story/s\ has\ no\ PR.\ Carry\ on\ from\ where\ you\ stopped\ and\ finish\ the\ story\,\ or\ say\ what\ blocks\ you.
-herdr agent wait w:7 --timeout \<ms\>
```

```diff
 herdr agent wait w:7 --timeout \<ms\>
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
 gh pr list -R https://github.com/o/r --head story/s --state all --json state -q \[.\[\]\ \|\ select\(.state\ \!=\ \"CLOSED\"\)\]\ \|\ length
 herdr agent prompt w:7 From\ swarm:\ you\ are\ idle\ and\ story/s\ has\ no\ PR.\ Carry\ on\ from\ where\ you\ stopped\ and\ finish\ the\ story\,\ or\ say\ what\ blocks\ you.
 herdr agent wait w:7 --timeout \<ms\>
 herdr agent read w:7 --source recent-unwrapped
+herdr agent read w:7 --source recent-unwrapped
+gh pr list -R https://github.com/o/r --head story/s --state all --json state -q \[.\[\]\ \|\ select\(.state\ \!=\ \"CLOSED\"\)\]\ \|\ length
+herdr agent prompt w:7 From\ swarm:\ you\ are\ idle\ and\ story/s\ has\ no\ PR.\ Carry\ on\ from\ where\ you\ stopped\ and\ finish\ the\ story\,\ or\ say\ what\ blocks\ you.
+herdr agent wait w:7 --timeout \<ms\>
+herdr agent read w:7 --source recent-unwrapped
+herdr agent read w:7 --source recent-unwrapped
```

## wait_nudged calls:[bash <run>/meta/shims/herdr agent list] herdr agent list

```diff
-herdr agent list
```

## wait_nudged calls:[bash <tree>/bin/swarm.sh wait s 60000] herdr agent read w:7 --source recent-unwrapped

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## wait_nudged calls:[bash <tree>/bin/swarm.sh wait s 60000] herdr agent read w:7 --source recent-unwrapped #2

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## wait_nudged calls:[bash <tree>/bin/swarm.sh wait s 60000] herdr agent read w:7 --source recent-unwrapped #3

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## wait_nudged calls:[bash <tree>/bin/swarm.sh wait s 60000] herdr agent read w:7 --source recent-unwrapped #4

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## wait_past_pushed calls:fg

```diff
^
+herdr agent list
```

## wait_past_pushed calls:[bash <run>/meta/shims/herdr agent list] herdr agent list

```diff
-herdr agent list
```

## wait_quiet calls:fg

```diff
^
+herdr agent list
```

```diff
 herdr agent read w:7 --source recent-unwrapped
+herdr agent read w:7 --source recent-unwrapped
```

## wait_quiet calls:[bash <run>/meta/shims/herdr agent list] herdr agent list

```diff
-herdr agent list
```

## wait_quiet calls:[bash <tree>/bin/swarm.sh wait s 60000] herdr agent read w:7 --source recent-unwrapped

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## wait_review_findings calls:fg

```diff
^
+herdr agent list
```

```diff
 herdr agent read w:7 --source recent-unwrapped
+herdr agent read w:7 --source recent-unwrapped
```

## wait_review_findings calls:[bash <run>/meta/shims/herdr agent list] herdr agent list

```diff
-herdr agent list
```

## wait_review_findings calls:[bash <tree>/bin/swarm.sh wait review-s 60000] herdr agent read w:7 --source recent-unwrapped

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## wait_review_no_findings calls:fg

```diff
^
+herdr agent list
```

```diff
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
+herdr agent list
+herdr agent read w:7 --source recent-unwrapped
+herdr agent read w:7 --source recent-unwrapped
```

## wait_review_no_findings calls:[bash <run>/meta/shims/herdr agent list] herdr agent list

```diff
-herdr agent list
```

## wait_review_no_findings calls:[bash <run>/meta/shims/herdr agent list] herdr agent list #2

```diff
-herdr agent list
```

## wait_review_no_findings calls:[bash <tree>/bin/swarm.sh wait review-s 10000] herdr agent read w:7 --source recent-unwrapped

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## wait_review_no_findings calls:[bash <tree>/bin/swarm.sh wait review-s 10000] herdr agent read w:7 --source recent-unwrapped #2

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## wait_review_slug_builder calls:fg

```diff
^
+herdr agent list
+herdr agent read w:7 --source recent-unwrapped
```

## wait_review_slug_builder calls:[bash <run>/meta/shims/herdr agent list] herdr agent list

```diff
-herdr agent list
```

## wait_review_slug_builder calls:[bash <tree>/bin/swarm.sh wait review-s 60000] herdr agent read w:7 --source recent-unwrapped

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## wait_stall calls:fg

```diff
 herdr agent read w:7 --source recent-unwrapped
+herdr agent read w:7 --source recent-unwrapped
```

## wait_stall calls:[bash <tree>/bin/swarm.sh wait --stall s 60000] herdr agent read w:7 --source recent-unwrapped

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## wait_stall_ladder calls:fg

```diff
 herdr agent read w:7 --source recent-unwrapped
+herdr agent read w:7 --source recent-unwrapped
```

## wait_stall_ladder calls:[bash <tree>/bin/swarm.sh wait --stall s 60000] herdr agent read w:7 --source recent-unwrapped

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## wait_stall_lead calls:fg

```diff
^
+herdr agent list
```

## wait_stall_lead calls:[bash <run>/meta/shims/herdr agent list] herdr agent list

```diff
-herdr agent list
```

## wait_until_report calls:fg

```diff
^
+herdr agent list
```

```diff
 herdr agent list
 herdr agent wait w:7 --timeout \<ms\>
 herdr agent read w:7 --source recent-unwrapped
+herdr agent read w:7 --source recent-unwrapped
+herdr agent list
```

```diff
 herdr agent read w:7 --source recent-unwrapped
 herdr agent list
 herdr agent wait w:7 --timeout \<ms\>
 herdr agent read w:7 --source recent-unwrapped
+herdr agent read w:7 --source recent-unwrapped
```

## wait_until_report calls:[bash <run>/meta/shims/herdr agent list] herdr agent list

```diff
-herdr agent list
```

## wait_until_report calls:[bash <run>/meta/shims/herdr agent list] herdr agent list #2

```diff
-herdr agent list
```

## wait_until_report calls:[bash <tree>/bin/swarm.sh wait --until-report conduct-e] herdr agent read w:7 --source recent-unwrapped

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## wait_until_report calls:[bash <tree>/bin/swarm.sh wait --until-report conduct-e] herdr agent read w:7 --source recent-unwrapped #2

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## wait_usage_dialog calls:fg

```diff
^
+herdr agent list
```

```diff
 herdr agent wait w:7 --timeout \<ms\>
+herdr agent read w:7 --source recent-unwrapped
```

```diff
 herdr pane send-keys w:7 2
 herdr agent read w:7 --source recent-unwrapped
+herdr agent read w:7 --source recent-unwrapped
```

## wait_usage_dialog calls:[bash <run>/meta/shims/herdr agent list] herdr agent list

```diff
-herdr agent list
```

## wait_usage_dialog calls:[bash <tree>/bin/swarm.sh wait s 60000] herdr agent read w:7 --source recent-unwrapped

```diff
-herdr agent read w:7 --source recent-unwrapped
```

## wait_usage_dialog calls:[bash <tree>/bin/swarm.sh wait s 60000] herdr agent read w:7 --source recent-unwrapped #2

```diff
-herdr agent read w:7 --source recent-unwrapped
```
