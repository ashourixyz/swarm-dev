---
story: dropped-switch
kind: stage
---

# dropped-lines and merge's dropped-lines hold run in Go

dropped-lines is a binary command now (cmd/swarm/dropped_cmd.go, internal/merge's DroppedCmd), and bash's dropped_hold is glue around the binary's `_dropped-hold` entry (cmd/swarm/dropped_hold.go, internal/merge's DroppedHold), which makes every read.
When gh's list of the PR's commits lacks the pinned head, bash read the head again with `within <wait> gh pr view <n> --repo <repo> --json headRefOid | json ...`, gh on the left of a pipe, which the run places as a background step of its own.
The Go makes the same call, with the same arguments, in the foreground, right after the list.
So on the four fixtures that reach that read (diff_fixtures_dropped.sh's three moved, stale and unread lists, and merge_readers_grant_moved) it moves from its own step to calls:fg.

When that read fails, bash's json helper printed a traceback on the empty answer, since only gh's stderr went to /dev/null.
The Go reads the failure as no head, as bash's exit code did, and prints no traceback: the held line is the same.
The traceback's lines are CI's Python 3.14's, as release-grant-switch's entry has them for the same helper.

Nothing else changes: the stdout, the exit, events.tsv and the board state are the same on every fixture.

## dropped_merge_list_moved calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json headRefOid

```diff
-gh pr view 7 --repo o/r --json headRefOid
```

## dropped_merge_list_moved calls:fg

```diff
 gh api --paginate --jq .\[\]\ \|\ \"\\\(.sha\)\ \\\(.parents\ \|\ length\)\" repos/o/r/pulls/7/commits\?per_page=100
+gh pr view 7 --repo o/r --json headRefOid
```

## dropped_merge_list_stale calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json headRefOid

```diff
-gh pr view 7 --repo o/r --json headRefOid
```

## dropped_merge_list_stale calls:fg

```diff
 gh api --paginate --jq .\[\]\ \|\ \"\\\(.sha\)\ \\\(.parents\ \|\ length\)\" repos/o/r/pulls/7/commits\?per_page=100
+gh pr view 7 --repo o/r --json headRefOid
```

## dropped_merge_list_unread calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json headRefOid

```diff
-gh pr view 7 --repo o/r --json headRefOid
```

## dropped_merge_list_unread calls:fg

```diff
 gh api --paginate --jq .\[\]\ \|\ \"\\\(.sha\)\ \\\(.parents\ \|\ length\)\" repos/o/r/pulls/7/commits\?per_page=100
+gh pr view 7 --repo o/r --json headRefOid
```

## merge_readers_grant_moved calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json headRefOid

```diff
-gh pr view 7 --repo o/r --json headRefOid
```

## merge_readers_grant_moved calls:fg

```diff
 gh api --paginate --jq .\[\]\ \|\ \"\\\(.sha\)\ \\\(.parents\ \|\ length\)\" repos/o/r/pulls/7/commits\?per_page=100
+gh pr view 7 --repo o/r --json headRefOid
```

## dropped_merge_list_unread stderr

```diff
-Traceback (most recent call last):
-  File "<string>", line 1, in <module>
-    import json,os,sys; d=json.load(sys.stdin); e=os.environ; print(d['headRefOid'])
-                          ~~~~~~~~~^^^^^^^^^^^
-  File "/usr/lib/python3.14/json/__init__.py", line 298, in load
-    return loads(fp.read(),
-        cls=cls, object_hook=object_hook,
-        parse_float=parse_float, parse_int=parse_int,
-        parse_constant=parse_constant, object_pairs_hook=object_pairs_hook, **kw)
-  File "/usr/lib/python3.14/json/__init__.py", line 352, in loads
-    return _default_decoder.decode(s)
-           ~~~~~~~~~~~~~~~~~~~~~~~^^^
-  File "/usr/lib/python3.14/json/decoder.py", line 345, in decode
-    obj, end = self.raw_decode(s, idx=_w(s, 0).end())
-               ~~~~~~~~~~~~~~~^^^^^^^^^^^^^^^^^^^^^^^
-  File "/usr/lib/python3.14/json/decoder.py", line 363, in raw_decode
-    raise JSONDecodeError("Expecting value", s, err.value) from None
-json.decoder.JSONDecodeError: Expecting value: line 1 column 1 (char 0)
```
