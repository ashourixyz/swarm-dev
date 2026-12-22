---
story: reconcile-switch
kind: stage
---

# reconcile runs in Go

The binary starts reconcile's `gh pr view` itself, so the run counts it on the foreground path.
The bash started it in a subshell of swarm.sh's, which the run labels as a step of its own.
The call, its arguments and its place in the run are the same.

A PR gh cannot read no longer prints Python's traceback, as no Python reads gh's answer now: the line gh printed and reconcile's own stay.

A failed read of who closed a PR names reconcile, as the `_combined-into` entry it named is gone.
The merge routes fixtures (tests/diff_fixtures_merge_routes.sh, added after this story merged) cross the same change, so the tag run against a tag before this story covers it here.

## dropped_merge_head_carried calls:[bash <tree>/bin/swarm.sh merge --head 29bca9d346df074b69baa153563d68e1379a0c7c https://github.com/o/r/pull/7] gh pr view https://github.com/o/r/pull/7 --json state

```diff
-gh pr view https://github.com/o/r/pull/7 --json state
```

## dropped_merge_head_carried calls:fg

```diff
 gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh pr view https://github.com/o/r/pull/7 --json state
```

## dropped_merge_head_clean calls:[bash <tree>/bin/swarm.sh merge --head 372e272368b2a761155a1d46a189547780e19693 https://github.com/o/r/pull/7] gh pr view https://github.com/o/r/pull/7 --json state

```diff
-gh pr view https://github.com/o/r/pull/7 --json state
```

## dropped_merge_head_clean calls:fg

```diff
 gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh pr view https://github.com/o/r/pull/7 --json state
```

## dropped_merge_head_space_clean calls:[bash <tree>/bin/swarm.sh merge --head 372e272368b2a761155a1d46a189547780e19693 https://github.com/o/r/pull/7] gh pr view https://github.com/o/r/pull/7 --json state

```diff
-gh pr view https://github.com/o/r/pull/7 --json state
```

## dropped_merge_head_space_clean calls:fg

```diff
 gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh pr view https://github.com/o/r/pull/7 --json state
```

## dropped_merge_no_merge calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view https://github.com/o/r/pull/7 --json state

```diff
-gh pr view https://github.com/o/r/pull/7 --json state
```

## dropped_merge_no_merge calls:fg

```diff
 gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh pr view https://github.com/o/r/pull/7 --json state
```

## dropped_merge_own_story calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view https://github.com/o/r/pull/7 --json state

```diff
-gh pr view https://github.com/o/r/pull/7 --json state
```

## dropped_merge_own_story calls:fg

```diff
 gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_base_board_other calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/other/pull/7] gh pr view https://github.com/o/other/pull/7 --json state

```diff
-gh pr view https://github.com/o/other/pull/7 --json state
```

## merge_base_board_other calls:fg

```diff
 gh api --paginate repos/o/other/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh pr view https://github.com/o/other/pull/7 --json state
```

## merge_base_board_own calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view https://github.com/o/r/pull/7 --json state

```diff
-gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_base_board_own calls:fg

```diff
 gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_base_landed_admin calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view https://github.com/o/r/pull/7 --json state

```diff
-gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_base_landed_admin calls:fg

```diff
 gh pr view 7 --repo o/r --json state\,headRefOid
+gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_base_pulled calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view https://github.com/o/r/pull/7 --json state

```diff
-gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_base_pulled calls:fg

```diff
 gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_base_second_round calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view https://github.com/o/r/pull/7 --json state

```diff
-gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_base_second_round calls:fg

```diff
 gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_direct calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view https://github.com/o/r/pull/7 --json state

```diff
-gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_direct calls:fg

```diff
 gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_elsewhere calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view https://github.com/o/r/pull/7 --json state

```diff
-gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_elsewhere calls:fg

```diff
 gh pr view 7 --repo o/r --json state\,headRefOid
+gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_flaky calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view https://github.com/o/r/pull/7 --json state

```diff
-gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_flaky calls:fg

```diff
 gh run rerun 99 --failed --repo o/r
 gh api --paginate repos/o/r/actions/runs\?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\&per_page=100
 gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_queue calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view https://github.com/o/r/pull/7 --json state

```diff
-gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_queue calls:fg

```diff
 gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_readers_code calls:[bash <tree>/bin/swarm.sh merge https://github.com/ashourixyz/swarm-dev/pull/7] gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state

```diff
-gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state
```

## merge_readers_code calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state
```

## merge_readers_unprotected calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view https://github.com/o/r/pull/7 --json state

```diff
-gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_readers_unprotected calls:fg

```diff
 gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_red_main calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view https://github.com/o/r/pull/7 --json state

```diff
-gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_red_main calls:fg

```diff
 gh repo view <root>/origin.git --json nameWithOwner
+gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_union_resolved calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view https://github.com/o/r/pull/7 --json state

```diff
-gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_union_resolved calls:fg

```diff
 gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh pr view https://github.com/o/r/pull/7 --json state
```

## reconcile_batch calls:[bash <tree>/bin/swarm.sh reconcile] gh pr view https://github.com/o/one/pull/7 --json state

```diff
-gh pr view https://github.com/o/one/pull/7 --json state
```

## reconcile_batch calls:[bash <tree>/bin/swarm.sh reconcile] gh pr view https://github.com/o/part/pull/2 --json state

```diff
-gh pr view https://github.com/o/part/pull/2 --json state
```

## reconcile_batch calls:fg

```diff
 gh api graphql -f query=query\ \{\ repository\(owner:\ \"o\"\,\ name:\ \"three\"\)\ \{\ p1:\ pullRequest\(number:\ 1\)\ \{\ state\ \}\ p2:\ pullRequest\(number:\ 2\)\ \{\ state\ \}\ p3:\ pullRequest\(number:\ 3\)\ \{\ state\ \}\ \}\ \}
+gh pr view https://github.com/o/part/pull/2 --json state
+gh pr view https://github.com/o/one/pull/7 --json state
```

## reconcile_combined stderr

```diff
-swarm: _combined-into: gh api repos/o/r/issues/4/comments?per_page=100 failed (exit 1)
+swarm: reconcile: gh api repos/o/r/issues/4/comments?per_page=100 failed (exit 1)
```

## reconcile_gone stderr

```diff
-Traceback (most recent call last):
-  File "<string>", line 1, in <module>
-    import json,os,sys; d=json.load(sys.stdin); e=os.environ; print(d['state'])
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

## reconcile_gone calls:[bash <tree>/bin/swarm.sh reconcile] gh pr view https://github.com/o/r/pull/1 --json state

```diff
-gh pr view https://github.com/o/r/pull/1 --json state
```

## reconcile_gone calls:[bash <tree>/bin/swarm.sh reconcile] gh pr view https://github.com/o/r/pull/2 --json state

```diff
-gh pr view https://github.com/o/r/pull/2 --json state
```

## reconcile_gone calls:fg

```diff
^
+gh pr view https://github.com/o/r/pull/1 --json state
+gh pr view https://github.com/o/r/pull/2 --json state
```

## reconcile_unread stderr

```diff
-Traceback (most recent call last):
-  File "<string>", line 1, in <module>
-    import json,os,sys; d=json.load(sys.stdin); e=os.environ; print(d['state'])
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

## reconcile_unread calls:[bash <tree>/bin/swarm.sh reconcile] gh pr view https://github.com/o/r/pull/1 --json state

```diff
-gh pr view https://github.com/o/r/pull/1 --json state
```

## reconcile_unread calls:fg

```diff
^
+gh pr view https://github.com/o/r/pull/1 --json state
```

## merge_queue_bad calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view https://github.com/o/r/pull/7 --json state

```diff
-gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_queue_bad calls:fg

```diff
 gh api graphql -f o=o -f r=r -F n=7 -f $'query=query($o: String!, $r: String!, $n: Int!) { repository(owner: $o, name: $r) { pullRequest(number: $n) {\n  id state headRefOid isInMergeQueue autoMergeRequest { enabledAt } mergeCommit { oid } mergeStateStatus mergeQueueEntry { state headCommit { oid } }\n  timelineItems(last: 5, itemTypes: [REMOVED_FROM_MERGE_QUEUE_EVENT]) { nodes { ... on RemovedFromMergeQueueEvent { reason createdAt } } } } } }'
+gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_grant_case calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view https://github.com/o/r/pull/7 --json state

```diff
-gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_grant_case calls:fg

```diff
 gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh pr view https://github.com/o/r/pull/7 --json state
```
