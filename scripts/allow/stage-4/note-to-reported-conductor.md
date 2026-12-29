---
story: note-to-reported-conductor
kind: fix
---

# A note to a conductor that has reported is refused

`swarm.sh tell <conductor> note` refuses a conductor that has written its report, naming the exit, and exits 1.
It writes no inbox and no `watch-seen`, and starts no later wake check, where it printed `noted` and the next `conduct` deleted the note.

## tell_note_report stdout

```diff
-noted conduct-e
```

## tell_note_report stderr

```diff
^
+swarm: tell: conduct-e was not noted: it has written its report (<root>/proj/.swarm/conduct-e.report.md), so it reads no more notes; read the report, run swarm.sh close conduct-e, then swarm.sh conduct e, and send the note to the new conductor
```

## tell_note_report exit

```diff
-0
+1
```

## tell_note_report files

```diff
-written <root>/proj/.swarm/inbox/conduct-e.md
-written <root>/proj/.swarm/state/watch-seen
```

## tell_note_report file:<root>/proj/.swarm/events.tsv

```diff
-<time>	tell:note	conduct-e	-	ok ~~ version=<version>
+<time>	tell:note	conduct-e	-	tell: conduct-e was not noted: it has written its report (<root>/proj/.swarm/conduct-e.report.md), so it reads no more notes; read the report, run swarm.sh close conduct-e, then swarm.sh conduct e, and send the note to the new conductor ~~ version=<version>
```

## tell_note_report calls:[swarm.sh _note-wake conduct-e <root>/proj/.swarm/inbox/conduct-e <epoch>.<token>] herdr agent list

```diff
-herdr agent list
```
