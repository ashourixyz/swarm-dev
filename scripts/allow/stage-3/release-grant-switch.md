---
story: release-grant-switch
pr: 2361
kind: stage
---

# merge --release's grant check runs in Go

release_grant now runs the binary's `_reader release-grant` (cmd/swarm/reader_release_grant.go, internal/release's Grant) through release_reader, where bash read the board itself and asked gh through release_done.
release_done ran `gh pr list ... | json ...` with gh on the left of a pipe, which the run places as a background step of its own.
The Go makes the same call, with the same arguments, in the foreground, after the release PR's plugin.json reads.
So it moves from its own step to calls:fg.

When gh fails, bash passed gh's stderr through and its json helper printed a traceback on the empty answer.
The Go reads gh's failure as gh unable to list the PRs, as bash's exit code did, and prints neither: the refusal line names it.
The traceback's lines are CI's Python 3.14's.

macOS's bash 3.2 also printed `view: unbound variable` from release_grant's EXIT trap, and its mktemp named the system's temp folder over TMPDIR.
bash 5, which CI runs, does neither, so no hunk is here for them.

## release_grant_board_state calls:[bash <tree>/bin/gh-shim/gh pr list --repo ashourixyz/swarm-dev --head story/kept --state merged --limit 100 --json mergeCommit] gh pr list --repo ashourixyz/swarm-dev --head story/kept --state merged --limit 100 --json mergeCommit

```diff
-gh pr list --repo ashourixyz/swarm-dev --head story/kept --state merged --limit 100 --json mergeCommit
```

## release_grant_board_state calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr list --repo ashourixyz/swarm-dev --head story/kept --state merged --limit 100 --json mergeCommit
```

## release_grant_gh_fails calls:[bash <tree>/bin/gh-shim/gh pr list --repo ashourixyz/swarm-dev --head story/kept --state merged --limit 100 --json mergeCommit] gh pr list --repo ashourixyz/swarm-dev --head story/kept --state merged --limit 100 --json mergeCommit

```diff
-gh pr list --repo ashourixyz/swarm-dev --head story/kept --state merged --limit 100 --json mergeCommit
```

## release_grant_gh_fails calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr list --repo ashourixyz/swarm-dev --head story/kept --state merged --limit 100 --json mergeCommit
```

## release_grant_gh_fails stderr

```diff
-gh: HTTP 502
-Traceback (most recent call last):
-  File "<string>", line 1, in <module>
-    import json,os,sys; d=json.load(sys.stdin); e=os.environ; print(' '.join((p.get('mergeCommit') or {}).get('oid') or '' for p in d))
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
