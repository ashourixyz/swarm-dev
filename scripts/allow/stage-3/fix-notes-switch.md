---
story: fix-notes-switch
kind: stage
---

# main_notes runs in Go

bash's main_notes read the failed attempt's log with `run_fail_lines ... | sed ... | ci_data | paste ...`.
Its gh call ran on the left of a pipe, which the run places as a background step of its own.
Now main_notes runs the binary's _main-notes entry, in a subshell it waits on at once.
It makes the same call, with the same arguments and at the same point, on the foreground path.
So the call moves from its own step to calls:fg, after the reads of CI on the merge commit and before reconcile's.
The fixtures are the two whose base CI passed on a rerun, in tests/diff_fixtures_fix_main.sh.
stdout, stderr, exit and files are the same.

## merge_flaky calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh run view 99 --repo o/r --attempt 1 --log-failed

```diff
-gh run view 99 --repo o/r --attempt 1 --log-failed
```

## merge_flaky calls:fg

```diff
 gh run rerun 99 --failed --repo o/r
 gh api --paginate repos/o/r/actions/runs\?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\&per_page=100
 gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh run view 99 --repo o/r --attempt 1 --log-failed
```

## merge_board_flaky calls:[bash <tree>/bin/swarm.sh merge --board https://github.com/o/r/pull/7] gh run view 99 --repo o/r --attempt 1 --log-failed

```diff
-gh run view 99 --repo o/r --attempt 1 --log-failed
```

## merge_board_flaky calls:fg

```diff
 gh run rerun 99 --failed --repo o/r
 gh api --paginate repos/o/r/actions/runs\?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\&per_page=100
 gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh run view 99 --repo o/r --attempt 1 --log-failed
```
