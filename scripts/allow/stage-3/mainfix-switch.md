---
story: mainfix-switch
kind: stage
---

# fix_main's read of which repo the project's clone is runs in Go

bash's fix_ancestry read it with `within <wait> gh repo view <origin> --json nameWithOwner | json ...`.
That gh call ran on the left of a pipe, which the run places as a background step of its own.
Now the binary's _fix-main and _fix-main-story make it themselves, on the foreground path, with the same arguments and at the same point: after the failed runs' logs are read and before the lock is taken.
So in each fixture where a red main gets its story, that call moves from a step of its own to calls:fg, after the log reads.
The fixtures are diff_fixtures_fix_main.sh's that run _fix-main, and the two merges whose CI on main is red: diff_fixtures_merge.sh's merge_red_main and release_upgrade_ci_red.
stdout, stderr, exit and files are the same.

## fix_main_run calls:[bash <tree>/bin/swarm.sh _fix-main . main b6e09f331b6e87695cbd35473ab9cc3dfe791680] gh repo view <root>/origin.git --json nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner
```

## fix_main_run calls:[bash <tree>/bin/swarm.sh _fix-main . main b6e09f331b6e87695cbd35473ab9cc3dfe791680] gh repo view <root>/origin.git --json nameWithOwner #2

```diff
-gh repo view <root>/origin.git --json nameWithOwner
```

## fix_main_run calls:fg

```diff
 gh api repos/o/r/branches/main/protection
 gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
 gh api --jq .sha repos/o/r/commits/main
 gh api --paginate repos/o/r/commits/b6e09f331b6e87695cbd35473ab9cc3dfe791680/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/b6e09f331b6e87695cbd35473ab9cc3dfe791680/status\?per_page=100
 gh api --paginate repos/o/r/commits/b6e09f331b6e87695cbd35473ab9cc3dfe791680
 gh api --paginate repos/o/r/rules/branches/main\?per_page=100
 gh api repos/o/r/branches/main/protection
 gh api --paginate repos/o/r/actions/runs\?head_sha=b6e09f331b6e87695cbd35473ab9cc3dfe791680\&per_page=100
 gh api --paginate repos/o/r/commits/b6e09f331b6e87695cbd35473ab9cc3dfe791680/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/b6e09f331b6e87695cbd35473ab9cc3dfe791680/status\?per_page=100
 gh api --paginate repos/o/r/rules/branches/main\?per_page=100
 gh api repos/o/r/branches/main/protection
 gh run view 99 --repo o/r --json status --jq .status
 gh run view 99 --repo o/r --log-failed
+gh repo view <root>/origin.git --json nameWithOwner
```

```diff
 gh repo view <root>/origin.git --json nameWithOwner
 gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
 gh api --jq .sha repos/o/r/commits/main
 gh api --paginate repos/o/r/commits/b6e09f331b6e87695cbd35473ab9cc3dfe791680/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/b6e09f331b6e87695cbd35473ab9cc3dfe791680/status\?per_page=100
 gh api --paginate repos/o/r/commits/b6e09f331b6e87695cbd35473ab9cc3dfe791680
 gh api --paginate repos/o/r/rules/branches/main\?per_page=100
 gh api repos/o/r/branches/main/protection
 gh api --paginate repos/o/r/actions/runs\?head_sha=b6e09f331b6e87695cbd35473ab9cc3dfe791680\&per_page=100
 gh api --paginate repos/o/r/commits/b6e09f331b6e87695cbd35473ab9cc3dfe791680/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/b6e09f331b6e87695cbd35473ab9cc3dfe791680/status\?per_page=100
 gh api --paginate repos/o/r/rules/branches/main\?per_page=100
 gh api repos/o/r/branches/main/protection
 gh run view 99 --repo o/r --json status --jq .status
 gh run view 99 --repo o/r --log-failed
+gh repo view <root>/origin.git --json nameWithOwner
```

## fix_main_retire calls:[bash <tree>/bin/swarm.sh _fix-main . main b6e09f331b6e87695cbd35473ab9cc3dfe791680] gh repo view <root>/origin.git --json nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner
```

## fix_main_retire calls:[bash <tree>/bin/swarm.sh _fix-main . main e66dda91fc2a0d1e7cb13f5910c93a65dedd5556] gh repo view <root>/origin.git --json nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner
```

## fix_main_retire calls:fg

```diff
 gh run view 98 --repo o/r --log-failed
+gh repo view <root>/origin.git --json nameWithOwner
```

```diff
 gh run view 99 --repo o/r --log-failed
+gh repo view <root>/origin.git --json nameWithOwner
```

## fix_main_green calls:[bash <tree>/bin/swarm.sh _fix-main . main b6e09f331b6e87695cbd35473ab9cc3dfe791680] gh repo view <root>/origin.git --json nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner
```

## fix_main_green calls:fg

```diff
 gh run view 99 --repo o/r --log-failed
+gh repo view <root>/origin.git --json nameWithOwner
```

## fix_main_move calls:[bash <tree>/bin/swarm.sh _fix-main rx main 8888888888888888888888888888888888888888] gh repo view <root>/origin.git --json nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner
```

## fix_main_move calls:[bash <tree>/bin/swarm.sh _fix-main rx main 9999999999999999999999999999999999999999] gh repo view <root>/origin.git --json nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner
```

## fix_main_move calls:fg

```diff
 gh run view 98 --repo o/rx --log-failed
+gh repo view <root>/origin.git --json nameWithOwner
```

```diff
 gh run view 99 --repo o/rx --log-failed
+gh repo view <root>/origin.git --json nameWithOwner
```

## merge_red_main calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh repo view <root>/origin.git --json nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner
```

## merge_red_main calls:fg

```diff
 gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh repo view <root>/origin.git --json nameWithOwner
```

## release_upgrade_ci_red calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh repo view <root>/origin.git --json nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner
```

## release_upgrade_ci_red calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh repo view <root>/origin.git --json nameWithOwner
```
