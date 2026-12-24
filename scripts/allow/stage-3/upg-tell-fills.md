---
story: upg-tell-fills
kind: stage
---

# The Go tell and note-wake read a conductor's state in process

The binary's tell (cmd/swarm/tell.go) and its later wake (cmd/swarm/note_wake.go) read the conductor's state through internal/upgradestate's State, in their own process, where they ran `swarm.sh _upgrade-state` before.
The `_upgrade-state` arm goes from bin/swarm.sh.
Each read makes the herdr calls bash's upgrade_state made, so the hunks below cover three changes:

- In the tell_note_*, tell_ladder_partway and step_up_auto_partway fixtures, the state read's herdr lists ran in a step of their own, labelled `[bash <tree>/bin/swarm.sh _upgrade-state ...]`, or in the wake's or the tell's background steps.
  The binary now makes them in the tell's own process, so they move to calls:fg, or to the `_note-wake` step for a wake's read.
  Each fixture makes as many herdr lists as before, but for the two *_partway fixtures' wakes.
- In tell_ladder_partway and step_up_auto_partway, herdr lists conduct-e idle, with no session on record, so its state is idle.
  The base's bash read gave busy on CI (tell-switch.md says so), so its wake also ran the between-turns check and listed herdr's agents twice more.
  The head's in-process read gives idle, so on CI its wake makes those two lists fewer.
  On macOS the base read idle and filed two of the wake's lists under a `[?]` step; these hunks are CI's, and do not apply there.
- The three body fixtures (conductor_note_body, ready_tell_body, story_note_body) answered `_upgrade-state` from their stub plugin root's swarm.sh.
  That answer goes, since the head never asks for it: herdr lists conduct-e's session, which the fixture's claude stub (notes_claude) reads as waiting, so the state is busy with no further read.
  The base tree still asks the stub, which says it has no answer on stderr, and the base, reading no state, skips the between-turns check's herdr list.
  So the base's stderr loses those lines and the head's calls:fg gains that list.
  Against a base whose stub still answers busy, the three fixtures are the same.

## conductor_note_body stderr

```diff
-stub swarm.sh: no answer for _upgrade-state conduct-e w:7
-stub swarm.sh: no answer for _upgrade-state conduct-e w:7
```

## conductor_note_body calls:fg

```diff
 herdr agent list
 herdr agent list
 herdr agent list
 herdr agent list
 herdr agent list
+herdr agent list
```

## ready_tell_body stderr

```diff
-stub swarm.sh: no answer for _upgrade-state conduct-e w:7
-stub swarm.sh: no answer for _upgrade-state conduct-e w:7
```

## ready_tell_body calls:fg

```diff
 herdr agent list
 herdr agent list
 herdr agent list
 herdr agent list
 herdr agent list
+herdr agent list
```

## step_up_auto_partway calls:[bash <tree>/bin/swarm.sh _note-wake conduct-e <root>/proj/.swarm/inbox/conduct-e <epoch>.<token>] herdr agent list

```diff
-herdr agent list
-herdr agent list
 herdr agent list
 herdr agent list
 herdr agent list
```

## step_up_auto_partway calls:[bash <tree>/bin/swarm.sh _upgrade-state conduct-e w:5] herdr agent list

```diff
-herdr agent list
```

## step_up_auto_partway calls:[bash <tree>/bin/swarm.sh _upgrade-state conduct-e w:5] herdr agent list #2

```diff
-herdr agent list
```

## step_up_auto_partway calls:fg

```diff
 herdr agent list
 herdr agent list
 herdr agent list
 herdr agent list
+herdr agent list
+herdr agent list
```

## story_note_body stderr

```diff
-stub swarm.sh: no answer for _upgrade-state conduct-e w:7
-stub swarm.sh: no answer for _upgrade-state conduct-e w:7
-stub swarm.sh: no answer for _upgrade-state conduct-e w:7
-stub swarm.sh: no answer for _upgrade-state conduct-e w:7
```

## story_note_body calls:fg

```diff
 herdr agent list
 herdr agent list
 herdr agent list
 herdr agent list
 herdr agent list
 herdr agent list
 herdr agent list
 herdr agent list
 herdr agent list
+herdr agent list
+herdr agent list
```

## tell_ladder_partway calls:[bash <tree>/bin/swarm.sh _note-wake conduct-e <root>/proj/.swarm/inbox/conduct-e <epoch>.<token>] herdr agent list

```diff
-herdr agent list
-herdr agent list
 herdr agent list
 herdr agent list
 herdr agent list
```

## tell_ladder_partway calls:[bash <tree>/bin/swarm.sh _upgrade-state conduct-e w:7] herdr agent list

```diff
-herdr agent list
```

## tell_ladder_partway calls:[bash <tree>/bin/swarm.sh _upgrade-state conduct-e w:7] herdr agent list #2

```diff
-herdr agent list
```

## tell_ladder_partway calls:fg

```diff
 herdr agent list
 herdr agent list
 herdr agent list
 herdr agent list
+herdr agent list
+herdr agent list
```

## tell_note_busy calls:[bash <tree>/bin/swarm.sh _upgrade-state conduct-e w:7] herdr agent list

```diff
-herdr agent list
```

## tell_note_busy calls:[bash <tree>/bin/swarm.sh _upgrade-state conduct-e w:7] herdr agent list #2

```diff
-herdr agent list
```

## tell_note_busy calls:fg

```diff
^
+herdr agent list
```

```diff
 herdr agent list
 herdr agent list
 herdr agent read w:7 --source recent-unwrapped
 herdr agent list
+herdr agent list
```

## tell_note_report calls:[bash <tree>/bin/swarm.sh _upgrade-state conduct-e w:7] herdr agent list

```diff
-herdr agent list
```

## tell_note_report calls:fg

```diff
 herdr agent list
 herdr agent list
+herdr agent list
```

## tell_note_sender calls:[background calls (FX_STEPS=one)] herdr agent list

```diff
 herdr agent list
-herdr agent list
-herdr agent list
```

## tell_note_sender calls:fg

```diff
 herdr agent list
 herdr agent list
 herdr agent list
 herdr agent list
 herdr agent list
 herdr agent list
+herdr agent list
+herdr agent list
```

## tell_note_two calls:[bash <tree>/bin/swarm.sh _upgrade-state conduct-e w:7] herdr agent list

```diff
-herdr agent list
```

## tell_note_two calls:[bash <tree>/bin/swarm.sh _upgrade-state conduct-e w:7] herdr agent list #2

```diff
-herdr agent list
```

## tell_note_two calls:[bash <tree>/bin/swarm.sh _upgrade-state conduct-e w:7] herdr agent list #3

```diff
-herdr agent list
```

## tell_note_two calls:fg

```diff
^
+herdr agent list
+herdr agent list
```

```diff
 herdr agent prompt w:7 From\ swarm:\ the\ lead\ left\ you\ a\ note\ in\ <root>/proj/.swarm/inbox/conduct-e.md.\ Process\ your\ inbox\ now\,\ as\ your\ brief\ says:\ if\ <root>/proj/.swarm/inbox/conduct-e.reading.md\ is\ there\,\ read\ it\,\ act\ on\ it\ and\ delete\ it\ first\;\ then\ mv\ the\ inbox\ to\ <root>/proj/.swarm/inbox/conduct-e.reading.md\,\ read\ that\ copy\,\ act\ on\ it\ and\ delete\ it.\ Then\ run\ swarm.sh\ unblock\ --startable\ e\ and\ start\ each\ story\ it\ prints\ as\ startable:\,\ by\ the\ rule\ in\ your\ brief.\ Then\ end\ your\ turn\,\ leaving\ any\ wait\ or\ watch\ you\ have\ running\ alone\;\ start\ one\ only\ if\ none\ runs.
 herdr agent list
 herdr agent list
+herdr agent list
```

## tell_note_wake calls:[bash <tree>/bin/swarm.sh _upgrade-state conduct-e w:7] herdr agent list

```diff
-herdr agent list
```

## tell_note_wake calls:[bash <tree>/bin/swarm.sh _upgrade-state conduct-e w:7] herdr agent list #2

```diff
-herdr agent list
```

## tell_note_wake calls:fg

```diff
^
+herdr agent list
+herdr agent list
```
