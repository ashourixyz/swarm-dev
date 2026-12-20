---
story: finish-port
kind: stage
---

# finish runs in the binary, and keeps its reason for a slug the board lacks

finish runs in the binary now, and finish_item, its bash, is gone.

bash read the item's file with `f="$(item_file "$1")" || exit 1`.
item_file's die ran in that command substitution, so its line reached stderr, but main's events.tsv line lost it and said `failed (exit 1)`.
The binary dies with the same line in its own process, so the events line keeps it, as it does for every other refusal of finish.

The board PR's body file is internal/boarditem's, made with the first free name of `swarm-finish.1`, `.2` and on under TMPDIR, as mktemp's random `swarm-finish.XXXXXX` was.
Its text, and the file's removal once the PR opens, are as they were.

## finish stdout

```diff
-event: finish nope failed (exit 1)
+event: finish nope no story or epic 'nope' in <root>/q/board
```

## finish file:<root>/q/proj/.swarm/events.tsv

```diff
-<time>	finish	nope	-	failed (exit 1) ~~ version=<version>
+<time>	finish	nope	-	no story or epic 'nope' in <root>/q/board ~~ version=<version>
```

## finish calls:fg

```diff
-gh pr create -R <root>/origin.git --base main --head board/finish-a --title Finish\ a --body-file <root>/tmp/swarm-finish.<tmp>
+gh pr create -R <root>/origin.git --base main --head board/finish-a --title Finish\ a --body-file <root>/tmp/swarm-finish.1
```

```diff
-gh pr create -R <root>/origin.git --base main --head board/finish-hf --title Finish\ hf --body-file <root>/tmp/swarm-finish.<tmp>
+gh pr create -R <root>/origin.git --base main --head board/finish-hf --title Finish\ hf --body-file <root>/tmp/swarm-finish.1
```

## drop calls:fg

drop's board PR goes through the same internal/boarditem, so its body file takes the first free name too.

```diff
-gh pr create -R <root>/origin.git --base main --head board/drop-e --title Drop\ e:\ too\ big\ to\ build --body-file <root>/tmp/swarm-drop.<tmp>
+gh pr create -R <root>/origin.git --base main --head board/drop-e --title Drop\ e:\ too\ big\ to\ build --body-file <root>/tmp/swarm-drop.1
```
