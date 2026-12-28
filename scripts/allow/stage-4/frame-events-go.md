---
story: frame-events-go
pr: 3040
kind: stage
---

# swarm.sh is the binary, for a command it starts in the background too

`bin/swarm.sh` now execs the binary for every ported command, and the binary runs under the name `swarm.sh`.
A detached `swarm.sh _note-wake`, `_fix-main` or `tell` was a bash with the binary under it, so the run named its step `bash <tree>/bin/swarm.sh ...`.
It is now one process, so the step is named `swarm.sh ...`.
Each such step makes the same calls, with the same arguments and in the same order.
The two prompt_stops fixtures name bash by its full path, `/usr/bin/bash` on CI's Linux, so their hunks do not apply on macOS, where it is `/bin/bash`.

A TERM to a `conduct` reaches that one process, which logs the run as `interrupted`.
Bash outlived the binary's exit 143 before, and logged `failed (exit 143)`.

## conduct_term file:<root>/proj/.swarm/events.tsv

```diff
-<time>	conduct	e	w:lead	failed (exit 143) ~~ version=<version>
+<time>	conduct	e	w:lead	interrupted ~~ version=<version>
```

## lead_wait_fix_main calls:[bash <tree>/bin/swarm.sh _fix-main . main 3333333333333333333333333333333333333333] gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner

```diff
-gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
-gh api --jq .sha repos/o/r/commits/main
-gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/check-runs\?per_page=100
-gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100
-gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333
-gh api --paginate repos/o/r/rules/branches/main\?per_page=100
-gh api --paginate repos/o/r/actions/runs\?head_sha=3333333333333333333333333333333333333333\&per_page=100
-gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/check-runs\?per_page=100
-gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100
-gh api --paginate repos/o/r/rules/branches/main\?per_page=100
-gh repo view https://github.com/o/r.git --json nameWithOwner
```

## lead_wait_fix_main calls:[swarm.sh _fix-main . main 3333333333333333333333333333333333333333] gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner

```diff
^
+gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh api --jq .sha repos/o/r/commits/main
+gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/check-runs\?per_page=100
+gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100
+gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333
+gh api --paginate repos/o/r/rules/branches/main\?per_page=100
+gh api --paginate repos/o/r/actions/runs\?head_sha=3333333333333333333333333333333333333333\&per_page=100
+gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/check-runs\?per_page=100
+gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100
+gh api --paginate repos/o/r/rules/branches/main\?per_page=100
+gh repo view https://github.com/o/r.git --json nameWithOwner
```

## prompt_stops_sleep_resume calls:[/usr/bin/bash <tree>/bin/swarm.sh tell pss resume <root>/proj/.swarm/lead/resume/pss.md] herdr agent list

```diff
-herdr agent list
-herdr agent list
-herdr agent list
-herdr agent list
-herdr agent get w:p1
-herdr agent prompt w:p1 $'From the conductor:\n\nwait --lead: the machine this swarm runs on went to sleep mid-response, which cut your last turn off, so what it printed may be incomplete. Before you repeat any step, check again the state you were acting on (the files, the branch, the PR and its checks), then carry on from where you stopped. (<time>)' --wait --until working --until blocked --timeout 60000
```

## prompt_stops_sleep_resume calls:[swarm.sh tell pss resume <root>/proj/.swarm/lead/resume/pss.md] herdr agent list

```diff
^
+herdr agent list
+herdr agent list
+herdr agent list
+herdr agent list
+herdr agent get w:p1
+herdr agent prompt w:p1 $'From the conductor:\n\nwait --lead: the machine this swarm runs on went to sleep mid-response, which cut your last turn off, so what it printed may be incomplete. Before you repeat any step, check again the state you were acting on (the files, the branch, the PR and its checks), then carry on from where you stopped. (<time>)' --wait --until working --until blocked --timeout 60000
```

## prompt_stops_sleep_resumed calls:[/usr/bin/bash <tree>/bin/swarm.sh tell pss resume <root>/proj/.swarm/lead/resume/pss.md] herdr agent list

```diff
-herdr agent list
-herdr agent list
-herdr agent list
-herdr agent list
-herdr agent get w:p1
-herdr agent prompt w:p1 $'From the conductor:\n\nwait --lead: the machine this swarm runs on went to sleep mid-response, which cut your last turn off, so what it printed may be incomplete. Before you repeat any step, check again the state you were acting on (the files, the branch, the PR and its checks), then carry on from where you stopped. (<time>)' --wait --until working --until blocked --timeout 60000
```

## prompt_stops_sleep_resumed calls:[swarm.sh tell pss resume <root>/proj/.swarm/lead/resume/pss.md] herdr agent list

```diff
^
+herdr agent list
+herdr agent list
+herdr agent list
+herdr agent list
+herdr agent get w:p1
+herdr agent prompt w:p1 $'From the conductor:\n\nwait --lead: the machine this swarm runs on went to sleep mid-response, which cut your last turn off, so what it printed may be incomplete. Before you repeat any step, check again the state you were acting on (the files, the branch, the PR and its checks), then carry on from where you stopped. (<time>)' --wait --until working --until blocked --timeout 60000
```

## step_up_auto_partway calls:[bash <tree>/bin/swarm.sh _note-wake conduct-e <root>/proj/.swarm/inbox/conduct-e <epoch>.<token>] herdr agent list

```diff
-herdr agent list
-herdr agent list
-herdr agent list
-herdr agent prompt w:5 From\ swarm:\ the\ lead\ left\ you\ a\ note\ in\ <root>/proj/.swarm/inbox/conduct-e.md.\ Process\ your\ inbox\ now\,\ as\ your\ brief\ says:\ if\ <root>/proj/.swarm/inbox/conduct-e.reading.md\ is\ there\,\ read\ it\,\ act\ on\ it\ and\ delete\ it\ first\;\ then\ mv\ the\ inbox\ to\ <root>/proj/.swarm/inbox/conduct-e.reading.md\,\ read\ that\ copy\,\ act\ on\ it\ and\ delete\ it.\ Then\ run\ swarm.sh\ unblock\ --startable\ e\ and\ start\ each\ story\ it\ prints\ as\ startable:\,\ by\ the\ rule\ in\ your\ brief.\ Then\ end\ your\ turn\,\ leaving\ any\ wait\ or\ watch\ you\ have\ running\ alone\;\ start\ one\ only\ if\ none\ runs.
```

## step_up_auto_partway calls:[swarm.sh _note-wake conduct-e <root>/proj/.swarm/inbox/conduct-e <epoch>.<token>] herdr agent list

```diff
^
+herdr agent list
+herdr agent list
+herdr agent list
+herdr agent prompt w:5 From\ swarm:\ the\ lead\ left\ you\ a\ note\ in\ <root>/proj/.swarm/inbox/conduct-e.md.\ Process\ your\ inbox\ now\,\ as\ your\ brief\ says:\ if\ <root>/proj/.swarm/inbox/conduct-e.reading.md\ is\ there\,\ read\ it\,\ act\ on\ it\ and\ delete\ it\ first\;\ then\ mv\ the\ inbox\ to\ <root>/proj/.swarm/inbox/conduct-e.reading.md\,\ read\ that\ copy\,\ act\ on\ it\ and\ delete\ it.\ Then\ run\ swarm.sh\ unblock\ --startable\ e\ and\ start\ each\ story\ it\ prints\ as\ startable:\,\ by\ the\ rule\ in\ your\ brief.\ Then\ end\ your\ turn\,\ leaving\ any\ wait\ or\ watch\ you\ have\ running\ alone\;\ start\ one\ only\ if\ none\ runs.
```

## tell_ladder_partway calls:[bash <tree>/bin/swarm.sh _note-wake conduct-e <root>/proj/.swarm/inbox/conduct-e <epoch>.<token>] herdr agent list

```diff
-herdr agent list
-herdr agent list
-herdr agent list
-herdr agent prompt w:7 From\ swarm:\ the\ lead\ left\ you\ a\ note\ in\ <root>/proj/.swarm/inbox/conduct-e.md.\ Process\ your\ inbox\ now\,\ as\ your\ brief\ says:\ if\ <root>/proj/.swarm/inbox/conduct-e.reading.md\ is\ there\,\ read\ it\,\ act\ on\ it\ and\ delete\ it\ first\;\ then\ mv\ the\ inbox\ to\ <root>/proj/.swarm/inbox/conduct-e.reading.md\,\ read\ that\ copy\,\ act\ on\ it\ and\ delete\ it.\ Then\ run\ swarm.sh\ unblock\ --startable\ e\ and\ start\ each\ story\ it\ prints\ as\ startable:\,\ by\ the\ rule\ in\ your\ brief.\ Then\ end\ your\ turn\,\ leaving\ any\ wait\ or\ watch\ you\ have\ running\ alone\;\ start\ one\ only\ if\ none\ runs.
```

## tell_ladder_partway calls:[swarm.sh _note-wake conduct-e <root>/proj/.swarm/inbox/conduct-e <epoch>.<token>] herdr agent list

```diff
^
+herdr agent list
+herdr agent list
+herdr agent list
+herdr agent prompt w:7 From\ swarm:\ the\ lead\ left\ you\ a\ note\ in\ <root>/proj/.swarm/inbox/conduct-e.md.\ Process\ your\ inbox\ now\,\ as\ your\ brief\ says:\ if\ <root>/proj/.swarm/inbox/conduct-e.reading.md\ is\ there\,\ read\ it\,\ act\ on\ it\ and\ delete\ it\ first\;\ then\ mv\ the\ inbox\ to\ <root>/proj/.swarm/inbox/conduct-e.reading.md\,\ read\ that\ copy\,\ act\ on\ it\ and\ delete\ it.\ Then\ run\ swarm.sh\ unblock\ --startable\ e\ and\ start\ each\ story\ it\ prints\ as\ startable:\,\ by\ the\ rule\ in\ your\ brief.\ Then\ end\ your\ turn\,\ leaving\ any\ wait\ or\ watch\ you\ have\ running\ alone\;\ start\ one\ only\ if\ none\ runs.
```

## tell_note_busy calls:[bash <tree>/bin/swarm.sh _note-wake conduct-e <root>/proj/.swarm/inbox/conduct-e <epoch>.<token>] herdr agent list

```diff
-herdr agent list
-herdr agent list
-herdr agent list
-herdr agent read w:7 --source recent-unwrapped
-herdr agent list
```

## tell_note_busy calls:[swarm.sh _note-wake conduct-e <root>/proj/.swarm/inbox/conduct-e <epoch>.<token>] herdr agent list

```diff
^
+herdr agent list
+herdr agent list
+herdr agent list
+herdr agent read w:7 --source recent-unwrapped
+herdr agent list
```

## tell_note_report calls:[bash <tree>/bin/swarm.sh _note-wake conduct-e <root>/proj/.swarm/inbox/conduct-e <epoch>.<token>] herdr agent list

```diff
-herdr agent list
```

## tell_note_report calls:[swarm.sh _note-wake conduct-e <root>/proj/.swarm/inbox/conduct-e <epoch>.<token>] herdr agent list

```diff
^
+herdr agent list
```

## tell_note_two calls:[bash <tree>/bin/swarm.sh _note-wake conduct-e <root>/proj/.swarm/inbox/conduct-e <epoch>.<token>] herdr agent list

```diff
-herdr agent list
-herdr agent list
-herdr agent list
-herdr agent prompt w:7 From\ swarm:\ the\ lead\ left\ you\ a\ note\ in\ <root>/proj/.swarm/inbox/conduct-e.md.\ Process\ your\ inbox\ now\,\ as\ your\ brief\ says:\ if\ <root>/proj/.swarm/inbox/conduct-e.reading.md\ is\ there\,\ read\ it\,\ act\ on\ it\ and\ delete\ it\ first\;\ then\ mv\ the\ inbox\ to\ <root>/proj/.swarm/inbox/conduct-e.reading.md\,\ read\ that\ copy\,\ act\ on\ it\ and\ delete\ it.\ Then\ run\ swarm.sh\ unblock\ --startable\ e\ and\ start\ each\ story\ it\ prints\ as\ startable:\,\ by\ the\ rule\ in\ your\ brief.\ Then\ end\ your\ turn\,\ leaving\ any\ wait\ or\ watch\ you\ have\ running\ alone\;\ start\ one\ only\ if\ none\ runs.
```

## tell_note_two calls:[swarm.sh _note-wake conduct-e <root>/proj/.swarm/inbox/conduct-e <epoch>.<token>] herdr agent list

```diff
^
+herdr agent list
+herdr agent list
+herdr agent list
+herdr agent prompt w:7 From\ swarm:\ the\ lead\ left\ you\ a\ note\ in\ <root>/proj/.swarm/inbox/conduct-e.md.\ Process\ your\ inbox\ now\,\ as\ your\ brief\ says:\ if\ <root>/proj/.swarm/inbox/conduct-e.reading.md\ is\ there\,\ read\ it\,\ act\ on\ it\ and\ delete\ it\ first\;\ then\ mv\ the\ inbox\ to\ <root>/proj/.swarm/inbox/conduct-e.reading.md\,\ read\ that\ copy\,\ act\ on\ it\ and\ delete\ it.\ Then\ run\ swarm.sh\ unblock\ --startable\ e\ and\ start\ each\ story\ it\ prints\ as\ startable:\,\ by\ the\ rule\ in\ your\ brief.\ Then\ end\ your\ turn\,\ leaving\ any\ wait\ or\ watch\ you\ have\ running\ alone\;\ start\ one\ only\ if\ none\ runs.
```

## tell_note_wake calls:[bash <tree>/bin/swarm.sh _note-wake conduct-e <root>/proj/.swarm/inbox/conduct-e <epoch>.<token>] herdr agent list

```diff
-herdr agent list
-herdr agent list
-herdr agent list
-herdr agent prompt w:7 From\ swarm:\ the\ lead\ left\ you\ a\ note\ in\ <root>/proj/.swarm/inbox/conduct-e.md.\ Process\ your\ inbox\ now\,\ as\ your\ brief\ says:\ if\ <root>/proj/.swarm/inbox/conduct-e.reading.md\ is\ there\,\ read\ it\,\ act\ on\ it\ and\ delete\ it\ first\;\ then\ mv\ the\ inbox\ to\ <root>/proj/.swarm/inbox/conduct-e.reading.md\,\ read\ that\ copy\,\ act\ on\ it\ and\ delete\ it.\ Then\ run\ swarm.sh\ unblock\ --startable\ e\ and\ start\ each\ story\ it\ prints\ as\ startable:\,\ by\ the\ rule\ in\ your\ brief.\ Then\ end\ your\ turn\,\ leaving\ any\ wait\ or\ watch\ you\ have\ running\ alone\;\ start\ one\ only\ if\ none\ runs.
```

## tell_note_wake calls:[swarm.sh _note-wake conduct-e <root>/proj/.swarm/inbox/conduct-e <epoch>.<token>] herdr agent list

```diff
^
+herdr agent list
+herdr agent list
+herdr agent list
+herdr agent prompt w:7 From\ swarm:\ the\ lead\ left\ you\ a\ note\ in\ <root>/proj/.swarm/inbox/conduct-e.md.\ Process\ your\ inbox\ now\,\ as\ your\ brief\ says:\ if\ <root>/proj/.swarm/inbox/conduct-e.reading.md\ is\ there\,\ read\ it\,\ act\ on\ it\ and\ delete\ it\ first\;\ then\ mv\ the\ inbox\ to\ <root>/proj/.swarm/inbox/conduct-e.reading.md\,\ read\ that\ copy\,\ act\ on\ it\ and\ delete\ it.\ Then\ run\ swarm.sh\ unblock\ --startable\ e\ and\ start\ each\ story\ it\ prints\ as\ startable:\,\ by\ the\ rule\ in\ your\ brief.\ Then\ end\ your\ turn\,\ leaving\ any\ wait\ or\ watch\ you\ have\ running\ alone\;\ start\ one\ only\ if\ none\ runs.
```
