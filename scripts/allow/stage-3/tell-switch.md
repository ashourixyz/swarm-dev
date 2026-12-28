---
story: tell-switch
kind: stage
---

# tell and its queued-tell check run in the binary

tell-switch adds the markers bin/ported/tell, _tell, _tell-queue-check and _tell-strays, so swarm.sh tell runs the binary's tell (cmd/swarm/tell.go), and deletes bash's tell_agent and the queue, check, note and wake functions it ran.
Each tell prints, exits and sends what it did before.
The hunks below cover three changes: some herdr calls now come from another process, so tests/diff_run.sh files them under other steps; a step-up's new builder gets SWARM_PROJECT; and the two body fixtures run the binary.

- A note's later wake was a subshell bash forked from the tell, a step labelled by the tell's own argv.
  The binary starts it as `swarm.sh _note-wake <name> <inbox> <token>`, a step labelled so, with the same calls.
- The note's two reads of the conductor's state, upgrade_state's bounded herdr lists, ran inside the tell's own bash.
  The binary runs them through `swarm.sh _upgrade-state`, so they are that run's steps.
- A tell to a busy agent read its pane for an API-error stop (api_stopped) inside the tell's bash.
  The binary runs `swarm.sh _api-stopped`, so the read is that run's step, in the turn_over fixtures' tells too.
  #2483 then moved that read to the foreground, so the hunks here only take it out of the tell's step, and wait-agent-pane-wire.md's add it to calls:fg.
- tell_check_api_stopped runs the queued-tell check itself, in the foreground, and bash's check handed the nudge to a `swarm.sh tell` of its own.
  The binary's check delivers it in its own process, so that tell's herdr calls move to calls:fg.
  arm-incident-stops-go added the fixture.
- bash started the queued-tell check and the step-up's note through `${BASH}`, so their steps' labels start with bash's full path (`/usr/bin/bash` on CI).
  The binary starts the check as `bash`, found on PATH, and the note's tell is now the binary's, so its calls move to the `_upgrade-state` and `_note-wake` steps above.
  In tell_ladder_partway the conductor reads busy on CI, so its wake also runs the between-turns check and lists herdr's agents three times, in both trees; on macOS it reads idle and lists them once, so that fixture's hunks apply only on CI.
- The step-up a findings tell makes now runs through `swarm.sh _ladder-step`, which the binary starts with SWARM_PROJECT set to the project, as it starts every bash arm.
  The new builder's launch wrapper exports SWARM_PROJECT then, as a builder started from an agent's shell already gets it.
- A note sent by swarm.sh merge read the conductor's state in a background step of the merge's bash.
  The binary makes that read on the foreground, so each note in the merge_*reconcile_fail fixtures moves one herdr list there.
- The two body fixtures (tests/diff_fixtures_tell_ladder.sh) run the binary's tell straight, and only on a tree with bin/ported/tell.
  Against a tree from before the switch, each adds the tell's herdr calls and the files it writes.
- step-up-fixtures' step_up_auto_partway sends the same note as tell_ladder_partway, from `_step-up` to a conductor in w:5.
  Its hunks are that fixture's, and apply only on CI for the same reason.


## tell_queued calls:[bash <tree>/bin/swarm.sh tell b1 findings <root>/msg] herdr agent read w:9 --source recent-unwrapped

```diff
-herdr agent read w:9 --source recent-unwrapped
```

## tell_note_wake calls:[bash <tree>/bin/swarm.sh _note-wake conduct-e <root>/proj/.swarm/inbox/conduct-e <epoch>.<token>] herdr agent list

```diff
^
+herdr agent list
+herdr agent list
+herdr agent list
+herdr agent prompt w:7 From\ swarm:\ the\ lead\ left\ you\ a\ note\ in\ <root>/proj/.swarm/inbox/conduct-e.md.\ Process\ your\ inbox\ now\,\ as\ your\ brief\ says:\ if\ <root>/proj/.swarm/inbox/conduct-e.reading.md\ is\ there\,\ read\ it\,\ act\ on\ it\ and\ delete\ it\ first\;\ then\ mv\ the\ inbox\ to\ <root>/proj/.swarm/inbox/conduct-e.reading.md\,\ read\ that\ copy\,\ act\ on\ it\ and\ delete\ it.\ Then\ run\ swarm.sh\ unblock\ --startable\ e\ and\ start\ each\ story\ it\ prints\ as\ startable:\,\ by\ the\ rule\ in\ your\ brief.\ Then\ end\ your\ turn\,\ leaving\ any\ wait\ or\ watch\ you\ have\ running\ alone\;\ start\ one\ only\ if\ none\ runs.
```

## tell_note_wake calls:[bash <tree>/bin/swarm.sh _upgrade-state conduct-e w:7] herdr agent list

```diff
^
+herdr agent list
```

## tell_note_wake calls:[bash <tree>/bin/swarm.sh _upgrade-state conduct-e w:7] herdr agent list #2

```diff
^
+herdr agent list
```

## tell_note_wake calls:[bash <tree>/bin/swarm.sh tell conduct-e note <root>/msg] herdr agent list

```diff
-herdr agent list
```

## tell_note_wake calls:[bash <tree>/bin/swarm.sh tell conduct-e note <root>/msg] herdr agent list #2

```diff
-herdr agent list
```

## tell_note_wake calls:[bash <tree>/bin/swarm.sh tell conduct-e note <root>/msg] herdr agent list #3

```diff
-herdr agent list
-herdr agent list
-herdr agent list
-herdr agent prompt w:7 From\ swarm:\ the\ lead\ left\ you\ a\ note\ in\ <root>/proj/.swarm/inbox/conduct-e.md.\ Process\ your\ inbox\ now\,\ as\ your\ brief\ says:\ if\ <root>/proj/.swarm/inbox/conduct-e.reading.md\ is\ there\,\ read\ it\,\ act\ on\ it\ and\ delete\ it\ first\;\ then\ mv\ the\ inbox\ to\ <root>/proj/.swarm/inbox/conduct-e.reading.md\,\ read\ that\ copy\,\ act\ on\ it\ and\ delete\ it.\ Then\ run\ swarm.sh\ unblock\ --startable\ e\ and\ start\ each\ story\ it\ prints\ as\ startable:\,\ by\ the\ rule\ in\ your\ brief.\ Then\ end\ your\ turn\,\ leaving\ any\ wait\ or\ watch\ you\ have\ running\ alone\;\ start\ one\ only\ if\ none\ runs.
```

## tell_note_busy calls:[bash <tree>/bin/swarm.sh _note-wake conduct-e <root>/proj/.swarm/inbox/conduct-e <epoch>.<token>] herdr agent list

```diff
^
+herdr agent list
+herdr agent list
+herdr agent list
+herdr agent read w:7 --source recent-unwrapped
+herdr agent list
```

## tell_note_busy calls:[bash <tree>/bin/swarm.sh _upgrade-state conduct-e w:7] herdr agent list

```diff
^
+herdr agent list
```

## tell_note_busy calls:[bash <tree>/bin/swarm.sh _upgrade-state conduct-e w:7] herdr agent list #2

```diff
^
+herdr agent list
```

## tell_note_busy calls:[bash <tree>/bin/swarm.sh tell conduct-e note <root>/msg] herdr agent list

```diff
-herdr agent list
```

## tell_note_busy calls:[bash <tree>/bin/swarm.sh tell conduct-e note <root>/msg] herdr agent list #2

```diff
-herdr agent list
```

## tell_note_busy calls:[bash <tree>/bin/swarm.sh tell conduct-e note <root>/msg] herdr agent list #3

```diff
-herdr agent list
-herdr agent list
-herdr agent list
-herdr agent read w:7 --source recent-unwrapped
-herdr agent list
```

## tell_note_report calls:[bash <tree>/bin/swarm.sh _note-wake conduct-e <root>/proj/.swarm/inbox/conduct-e <epoch>.<token>] herdr agent list

```diff
^
+herdr agent list
```

## tell_note_report calls:[bash <tree>/bin/swarm.sh _upgrade-state conduct-e w:7] herdr agent list

```diff
^
+herdr agent list
```

## tell_note_report calls:[bash <tree>/bin/swarm.sh tell conduct-e note <root>/msg] herdr agent list

```diff
-herdr agent list
```

## tell_note_report calls:[bash <tree>/bin/swarm.sh tell conduct-e note <root>/msg] herdr agent list #2

```diff
-herdr agent list
```

## tell_note_two calls:[bash <tree>/bin/swarm.sh _note-wake conduct-e <root>/proj/.swarm/inbox/conduct-e <epoch>.<token>] herdr agent list

```diff
^
+herdr agent list
+herdr agent list
+herdr agent list
+herdr agent prompt w:7 From\ swarm:\ the\ lead\ left\ you\ a\ note\ in\ <root>/proj/.swarm/inbox/conduct-e.md.\ Process\ your\ inbox\ now\,\ as\ your\ brief\ says:\ if\ <root>/proj/.swarm/inbox/conduct-e.reading.md\ is\ there\,\ read\ it\,\ act\ on\ it\ and\ delete\ it\ first\;\ then\ mv\ the\ inbox\ to\ <root>/proj/.swarm/inbox/conduct-e.reading.md\,\ read\ that\ copy\,\ act\ on\ it\ and\ delete\ it.\ Then\ run\ swarm.sh\ unblock\ --startable\ e\ and\ start\ each\ story\ it\ prints\ as\ startable:\,\ by\ the\ rule\ in\ your\ brief.\ Then\ end\ your\ turn\,\ leaving\ any\ wait\ or\ watch\ you\ have\ running\ alone\;\ start\ one\ only\ if\ none\ runs.
```

## tell_note_two calls:[bash <tree>/bin/swarm.sh _upgrade-state conduct-e w:7] herdr agent list

```diff
^
+herdr agent list
```

## tell_note_two calls:[bash <tree>/bin/swarm.sh _upgrade-state conduct-e w:7] herdr agent list #2

```diff
^
+herdr agent list
```

## tell_note_two calls:[bash <tree>/bin/swarm.sh _upgrade-state conduct-e w:7] herdr agent list #3

```diff
^
+herdr agent list
```

## tell_note_two calls:[bash <tree>/bin/swarm.sh tell conduct-e note <root>/msg] herdr agent list

```diff
-herdr agent list
```

## tell_note_two calls:[bash <tree>/bin/swarm.sh tell conduct-e note <root>/msg] herdr agent list #2

```diff
-herdr agent list
```

## tell_note_two calls:[bash <tree>/bin/swarm.sh tell conduct-e note <root>/msg] herdr agent list #3

```diff
-herdr agent list
```

## tell_note_two calls:[bash <tree>/bin/swarm.sh tell conduct-e note <root>/msg] herdr agent list #4

```diff
-herdr agent list
-herdr agent list
-herdr agent list
-herdr agent prompt w:7 From\ swarm:\ the\ lead\ left\ you\ a\ note\ in\ <root>/proj/.swarm/inbox/conduct-e.md.\ Process\ your\ inbox\ now\,\ as\ your\ brief\ says:\ if\ <root>/proj/.swarm/inbox/conduct-e.reading.md\ is\ there\,\ read\ it\,\ act\ on\ it\ and\ delete\ it\ first\;\ then\ mv\ the\ inbox\ to\ <root>/proj/.swarm/inbox/conduct-e.reading.md\,\ read\ that\ copy\,\ act\ on\ it\ and\ delete\ it.\ Then\ run\ swarm.sh\ unblock\ --startable\ e\ and\ start\ each\ story\ it\ prints\ as\ startable:\,\ by\ the\ rule\ in\ your\ brief.\ Then\ end\ your\ turn\,\ leaving\ any\ wait\ or\ watch\ you\ have\ running\ alone\;\ start\ one\ only\ if\ none\ runs.
```

## tell_ladder_partway calls:[/usr/bin/bash <tree>/bin/swarm.sh tell conduct-e note <root>/tmp/swarm-note.<tmp>] herdr agent list

```diff
-herdr agent list
```

## tell_ladder_partway calls:[/usr/bin/bash <tree>/bin/swarm.sh tell conduct-e note <root>/tmp/swarm-note.<tmp>] herdr agent list #2

```diff
-herdr agent list
```

## tell_ladder_partway calls:[/usr/bin/bash <tree>/bin/swarm.sh tell conduct-e note <root>/tmp/swarm-note.<tmp>] herdr agent list #3

```diff
-herdr agent list
-herdr agent list
-herdr agent list
-herdr agent prompt w:7 From\ swarm:\ the\ lead\ left\ you\ a\ note\ in\ <root>/proj/.swarm/inbox/conduct-e.md.\ Process\ your\ inbox\ now\,\ as\ your\ brief\ says:\ if\ <root>/proj/.swarm/inbox/conduct-e.reading.md\ is\ there\,\ read\ it\,\ act\ on\ it\ and\ delete\ it\ first\;\ then\ mv\ the\ inbox\ to\ <root>/proj/.swarm/inbox/conduct-e.reading.md\,\ read\ that\ copy\,\ act\ on\ it\ and\ delete\ it.\ Then\ run\ swarm.sh\ unblock\ --startable\ e\ and\ start\ each\ story\ it\ prints\ as\ startable:\,\ by\ the\ rule\ in\ your\ brief.\ Then\ end\ your\ turn\,\ leaving\ any\ wait\ or\ watch\ you\ have\ running\ alone\;\ start\ one\ only\ if\ none\ runs.
```

## tell_ladder_partway calls:[bash <tree>/bin/swarm.sh _note-wake conduct-e <root>/proj/.swarm/inbox/conduct-e <epoch>.<token>] herdr agent list

```diff
^
+herdr agent list
+herdr agent list
+herdr agent list
+herdr agent prompt w:7 From\ swarm:\ the\ lead\ left\ you\ a\ note\ in\ <root>/proj/.swarm/inbox/conduct-e.md.\ Process\ your\ inbox\ now\,\ as\ your\ brief\ says:\ if\ <root>/proj/.swarm/inbox/conduct-e.reading.md\ is\ there\,\ read\ it\,\ act\ on\ it\ and\ delete\ it\ first\;\ then\ mv\ the\ inbox\ to\ <root>/proj/.swarm/inbox/conduct-e.reading.md\,\ read\ that\ copy\,\ act\ on\ it\ and\ delete\ it.\ Then\ run\ swarm.sh\ unblock\ --startable\ e\ and\ start\ each\ story\ it\ prints\ as\ startable:\,\ by\ the\ rule\ in\ your\ brief.\ Then\ end\ your\ turn\,\ leaving\ any\ wait\ or\ watch\ you\ have\ running\ alone\;\ start\ one\ only\ if\ none\ runs.
```

## tell_ladder_partway calls:[bash <tree>/bin/swarm.sh _upgrade-state conduct-e w:7] herdr agent list

```diff
^
+herdr agent list
```

## tell_ladder_partway calls:[bash <tree>/bin/swarm.sh _upgrade-state conduct-e w:7] herdr agent list #2

```diff
^
+herdr agent list
```

## tell_ladder_step_up file:<root>/hs/b1.1

```diff
 export SWARM_NOTE_WAKE_SECS=1
+export SWARM_PROJECT=<root>/proj
```

## tell_body files

```diff
^
+written <root>/h/claude.json
+written <root>/h/claude.log
+written <root>/proj/.swarm/tells/b1.nudge.sent
```

## tell_body file:<root>/h/claude.json

```diff
^
+[{"sessionId": "sb", "status": "busy"}]
```

## tell_body file:<root>/h/claude.log

```diff
^
+agents --json
+agents --json
```

## tell_body file:<root>/proj/.swarm/tells/b1.nudge.sent

```diff
^
+<born>
```

## tell_body calls:fg

```diff
^
+herdr agent list
+herdr agent list
+herdr agent get w:9
+herdr agent prompt w:9 $'From the conductor:\n\nFix the flaky test: seed 1234567890123456789 failed.' --wait --until working --until blocked --timeout 60000
```

## tell_queue_body files

```diff
^
+written <root>/h/claude.log
+written <root>/proj/.swarm/tells/b1.later
+written <root>/proj/.swarm/tells/b1.nudge
```

## tell_queue_body file:<root>/h/claude.log

```diff
^
+agents --json
```

## tell_queue_body file:<root>/proj/.swarm/tells/b1.later

```diff
^
+<epoch> <token> <pid>
```

## tell_queue_body file:<root>/proj/.swarm/tells/b1.nudge

```diff
^
+b1 w:9 conductor <born>
+Fix the flaky test: seed 1234567890123456789 failed.
```

## tell_queue_body calls:fg

```diff
^
+herdr agent list
+herdr agent read w:9 --source recent-unwrapped
```

## turn_over_prompt calls:[bash <tree>/bin/swarm.sh tell tob nudge <root>/nudge.md] herdr agent read w:p1 --source recent-unwrapped

```diff
-herdr agent read w:p1 --source recent-unwrapped
```

## turn_over_unreadable calls:[bash <tree>/bin/swarm.sh tell tob nudge <root>/nudge.md] herdr agent read w:p1 --source recent-unwrapped

```diff
-herdr agent read w:p1 --source recent-unwrapped
```

## turn_over_ended calls:[bash <tree>/bin/swarm.sh tell tob nudge <root>/nudge.md] herdr agent read w:p1 --source recent-unwrapped

```diff
-herdr agent read w:p1 --source recent-unwrapped
```

## turn_over_sidechain calls:[bash <tree>/bin/swarm.sh tell tob nudge <root>/nudge.md] herdr agent read w:p1 --source recent-unwrapped

```diff
-herdr agent read w:p1 --source recent-unwrapped
```

## turn_over_past_tail calls:[bash <tree>/bin/swarm.sh tell tob nudge <root>/nudge.md] herdr agent read w:p1 --source recent-unwrapped

```diff
-herdr agent read w:p1 --source recent-unwrapped
```

## turn_over_tool_use calls:[bash <tree>/bin/swarm.sh tell tob nudge <root>/nudge.md] herdr agent read w:p1 --source recent-unwrapped

```diff
-herdr agent read w:p1 --source recent-unwrapped
```

## turn_over_no_log calls:[bash <tree>/bin/swarm.sh tell tob nudge <root>/nudge.md] herdr agent read w:p1 --source recent-unwrapped

```diff
-herdr agent read w:p1 --source recent-unwrapped
```

## turn_over_synthetic calls:[bash <tree>/bin/swarm.sh tell tob nudge <root>/nudge.md] herdr agent read w:p1 --source recent-unwrapped

```diff
-herdr agent read w:p1 --source recent-unwrapped
```

## merge_reconcile_fail calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] herdr agent list

```diff
-herdr agent list
```

## merge_reconcile_fail calls:fg

```diff
 gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
 herdr agent list
+herdr agent list
```

## merge_board_reconcile_fail calls:[bash <tree>/bin/swarm.sh merge --board https://github.com/o/r/pull/7] herdr agent list

```diff
-herdr agent list
```

## merge_board_reconcile_fail calls:[bash <tree>/bin/swarm.sh merge --board https://github.com/o/r/pull/7] herdr agent list #2

```diff
-herdr agent list
```

## merge_board_reconcile_fail calls:fg

```diff
 gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
 herdr agent list
+herdr agent list
+herdr agent list
```

## merge_elsewhere_reconcile_fail calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] herdr agent list

```diff
-herdr agent list
```

## merge_elsewhere_reconcile_fail calls:fg

```diff
 gh pr view 7 --repo o/r --json state\,headRefOid
 herdr agent list
+herdr agent list
```

## step_up_auto_partway calls:[/usr/bin/bash <tree>/bin/swarm.sh tell conduct-e note <root>/tmp/swarm-note.<tmp>] herdr agent list

```diff
-herdr agent list
```

## step_up_auto_partway calls:[/usr/bin/bash <tree>/bin/swarm.sh tell conduct-e note <root>/tmp/swarm-note.<tmp>] herdr agent list #2

```diff
-herdr agent list
```

## step_up_auto_partway calls:[/usr/bin/bash <tree>/bin/swarm.sh tell conduct-e note <root>/tmp/swarm-note.<tmp>] herdr agent list #3

```diff
-herdr agent list
-herdr agent list
-herdr agent list
-herdr agent prompt w:5 From\ swarm:\ the\ lead\ left\ you\ a\ note\ in\ <root>/proj/.swarm/inbox/conduct-e.md.\ Process\ your\ inbox\ now\,\ as\ your\ brief\ says:\ if\ <root>/proj/.swarm/inbox/conduct-e.reading.md\ is\ there\,\ read\ it\,\ act\ on\ it\ and\ delete\ it\ first\;\ then\ mv\ the\ inbox\ to\ <root>/proj/.swarm/inbox/conduct-e.reading.md\,\ read\ that\ copy\,\ act\ on\ it\ and\ delete\ it.\ Then\ run\ swarm.sh\ unblock\ --startable\ e\ and\ start\ each\ story\ it\ prints\ as\ startable:\,\ by\ the\ rule\ in\ your\ brief.\ Then\ end\ your\ turn\,\ leaving\ any\ wait\ or\ watch\ you\ have\ running\ alone\;\ start\ one\ only\ if\ none\ runs.
```

## step_up_auto_partway calls:[bash <tree>/bin/swarm.sh _note-wake conduct-e <root>/proj/.swarm/inbox/conduct-e <epoch>.<token>] herdr agent list

```diff
^
+herdr agent list
+herdr agent list
+herdr agent list
+herdr agent prompt w:5 From\ swarm:\ the\ lead\ left\ you\ a\ note\ in\ <root>/proj/.swarm/inbox/conduct-e.md.\ Process\ your\ inbox\ now\,\ as\ your\ brief\ says:\ if\ <root>/proj/.swarm/inbox/conduct-e.reading.md\ is\ there\,\ read\ it\,\ act\ on\ it\ and\ delete\ it\ first\;\ then\ mv\ the\ inbox\ to\ <root>/proj/.swarm/inbox/conduct-e.reading.md\,\ read\ that\ copy\,\ act\ on\ it\ and\ delete\ it.\ Then\ run\ swarm.sh\ unblock\ --startable\ e\ and\ start\ each\ story\ it\ prints\ as\ startable:\,\ by\ the\ rule\ in\ your\ brief.\ Then\ end\ your\ turn\,\ leaving\ any\ wait\ or\ watch\ you\ have\ running\ alone\;\ start\ one\ only\ if\ none\ runs.
```

## step_up_auto_partway calls:[bash <tree>/bin/swarm.sh _upgrade-state conduct-e w:5] herdr agent list

```diff
^
+herdr agent list
```

## step_up_auto_partway calls:[bash <tree>/bin/swarm.sh _upgrade-state conduct-e w:5] herdr agent list #2

```diff
^
+herdr agent list
```

## tell_check_api_stopped calls:[/usr/bin/bash <tree>/bin/swarm.sh tell b1 nudge <root>/tmp/swarm-tell-queued.<tmp>] herdr agent list

```diff
-herdr agent list
-herdr agent read w:9 --source recent-unwrapped
-herdr agent list
-herdr agent get w:9
-herdr agent prompt w:9 $'From the conductor:\n\nFix the flaky test.' --wait --until working --until blocked --timeout 5000
```

## tell_check_api_stopped calls:fg

```diff
 herdr agent read w:9 --source recent-unwrapped
 herdr agent list
+herdr agent list
+herdr agent read w:9 --source recent-unwrapped
+herdr agent list
+herdr agent get w:9
+herdr agent prompt w:9 $'From the conductor:\n\nFix the flaky test.' --wait --until working --until blocked --timeout 5000
```
