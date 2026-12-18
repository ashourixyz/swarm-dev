---
story: union-switch
pr: 2423
kind: stage
---

# merge's own merge of the base, on a list-file conflict, runs in Go

base_union is now one binary_run line: the binary's `_base-union` entry (cmd/swarm/base_union.go, internal/merge's Union) makes every read, the signed commit and the push.
bash read whether the PR's branch is in a fork with `within <wait> gh pr view <pr> --repo <repo> --json isCrossRepository | json ...`, gh on the left of a pipe, which the run places as a background step of its own.
The Go makes the same call, with the same arguments, in the foreground, right after the request to merge the base in.
So on every fixture that reaches the union it moves from its own step to calls:fg.
Nothing else changes: the stdout, stderr, exit, events.tsv, the stub gpg's log and the pushed commit's object are the same.

macOS's bash 3.2 also printed `tmp: unbound variable` from base_union's EXIT trap, which then left its swarm-union temp folder in TMPDIR, where CI's bash 5 runs the trap, so no hunk is here for them.

## merge_union_other_file calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json isCrossRepository

```diff
-gh pr view 7 --repo o/r --json isCrossRepository
```

## merge_union_other_file calls:fg

```diff
 gh api -X PUT -f expected_head_sha=aca8ef535101a3d5b503eefc1349b70cb488ba6f repos/o/r/pulls/7/update-branch
+gh pr view 7 --repo o/r --json isCrossRepository
```

## merge_union_pull_first calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json isCrossRepository

```diff
-gh pr view 7 --repo o/r --json isCrossRepository
```

## merge_union_pull_first calls:fg

```diff
 gh api -X PUT -f expected_head_sha=134852b0d3d60f8a1ae2ed700b3f155add7748ce repos/o/r/pulls/7/update-branch
+gh pr view 7 --repo o/r --json isCrossRepository
```

## merge_union_push_refused calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json isCrossRepository

```diff
-gh pr view 7 --repo o/r --json isCrossRepository
```

## merge_union_push_refused calls:fg

```diff
 gh api -X PUT -f expected_head_sha=a80ceae5c43c69d5a05113b4da391a5281e936dd repos/o/r/pulls/7/update-branch
+gh pr view 7 --repo o/r --json isCrossRepository
```

## merge_union_resolved calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json isCrossRepository

```diff
-gh pr view 7 --repo o/r --json isCrossRepository
```

## merge_union_resolved calls:fg

```diff
 gh api -X PUT -f expected_head_sha=a80ceae5c43c69d5a05113b4da391a5281e936dd repos/o/r/pulls/7/update-branch
+gh pr view 7 --repo o/r --json isCrossRepository
```
