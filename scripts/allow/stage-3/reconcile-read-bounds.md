---
story: reconcile-read-bounds
pr: 2544
kind: fix
---

# reconcile's gh pr view moves from the shim's step to swarm.sh's

pr_state reads one PR in a pipeline, `gh pr view <url> --json state | json ...`, inside a command substitution.
The base tree ran gh as that pipeline's first element, so bash exec'd bin/gh-shim/gh there, and the run labels the step by the shim's argv.
This tree runs the call under within, through the function reconcile_gh, so bash forks a subshell for that element, which runs perl and then the shim; the run labels the step by that subshell's argv, swarm.sh's.
The call, its arguments and its place in the run are the same: only the step's label moves.
The merge routes fixtures (tests/diff_fixtures_merge_routes.sh, added after this story merged) cross the same change, so the tag run against a tag before this story covers it here.

## dropped_merge_head_carried calls:[bash <tree>/bin/gh-shim/gh pr view https://github.com/o/r/pull/7 --json state] gh pr view https://github.com/o/r/pull/7 --json state

```diff
-gh pr view https://github.com/o/r/pull/7 --json state
```

## dropped_merge_head_carried calls:[bash <tree>/bin/swarm.sh merge --head 29bca9d346df074b69baa153563d68e1379a0c7c https://github.com/o/r/pull/7] gh pr view https://github.com/o/r/pull/7 --json state

```diff
^
+gh pr view https://github.com/o/r/pull/7 --json state
```

## dropped_merge_head_clean calls:[bash <tree>/bin/gh-shim/gh pr view https://github.com/o/r/pull/7 --json state] gh pr view https://github.com/o/r/pull/7 --json state

```diff
-gh pr view https://github.com/o/r/pull/7 --json state
```

## dropped_merge_head_clean calls:[bash <tree>/bin/swarm.sh merge --head 372e272368b2a761155a1d46a189547780e19693 https://github.com/o/r/pull/7] gh pr view https://github.com/o/r/pull/7 --json state

```diff
^
+gh pr view https://github.com/o/r/pull/7 --json state
```

## dropped_merge_head_space_clean calls:[bash <tree>/bin/gh-shim/gh pr view https://github.com/o/r/pull/7 --json state] gh pr view https://github.com/o/r/pull/7 --json state

```diff
-gh pr view https://github.com/o/r/pull/7 --json state
```

## dropped_merge_head_space_clean calls:[bash <tree>/bin/swarm.sh merge --head 372e272368b2a761155a1d46a189547780e19693 https://github.com/o/r/pull/7] gh pr view https://github.com/o/r/pull/7 --json state

```diff
^
+gh pr view https://github.com/o/r/pull/7 --json state
```

## dropped_merge_no_merge calls:[bash <tree>/bin/gh-shim/gh pr view https://github.com/o/r/pull/7 --json state] gh pr view https://github.com/o/r/pull/7 --json state

```diff
-gh pr view https://github.com/o/r/pull/7 --json state
```

## dropped_merge_no_merge calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view https://github.com/o/r/pull/7 --json state

```diff
^
+gh pr view https://github.com/o/r/pull/7 --json state
```

## dropped_merge_own_story calls:[bash <tree>/bin/gh-shim/gh pr view https://github.com/o/r/pull/7 --json state] gh pr view https://github.com/o/r/pull/7 --json state

```diff
-gh pr view https://github.com/o/r/pull/7 --json state
```

## dropped_merge_own_story calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view https://github.com/o/r/pull/7 --json state

```diff
^
+gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_base_board_other calls:[bash <tree>/bin/gh-shim/gh pr view https://github.com/o/other/pull/7 --json state] gh pr view https://github.com/o/other/pull/7 --json state

```diff
-gh pr view https://github.com/o/other/pull/7 --json state
```

## merge_base_board_other calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/other/pull/7] gh pr view https://github.com/o/other/pull/7 --json state

```diff
^
+gh pr view https://github.com/o/other/pull/7 --json state
```

## merge_base_board_own calls:[bash <tree>/bin/gh-shim/gh pr view https://github.com/o/r/pull/7 --json state] gh pr view https://github.com/o/r/pull/7 --json state

```diff
-gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_base_board_own calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view https://github.com/o/r/pull/7 --json state

```diff
^
+gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_base_landed_admin calls:[bash <tree>/bin/gh-shim/gh pr view https://github.com/o/r/pull/7 --json state] gh pr view https://github.com/o/r/pull/7 --json state

```diff
-gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_base_landed_admin calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view https://github.com/o/r/pull/7 --json state

```diff
^
+gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_base_pulled calls:[bash <tree>/bin/gh-shim/gh pr view https://github.com/o/r/pull/7 --json state] gh pr view https://github.com/o/r/pull/7 --json state

```diff
-gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_base_pulled calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view https://github.com/o/r/pull/7 --json state

```diff
^
+gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_base_second_round calls:[bash <tree>/bin/gh-shim/gh pr view https://github.com/o/r/pull/7 --json state] gh pr view https://github.com/o/r/pull/7 --json state

```diff
-gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_base_second_round calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view https://github.com/o/r/pull/7 --json state

```diff
^
+gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_direct calls:[bash <tree>/bin/gh-shim/gh pr view https://github.com/o/r/pull/7 --json state] gh pr view https://github.com/o/r/pull/7 --json state

```diff
-gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_direct calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view https://github.com/o/r/pull/7 --json state

```diff
^
+gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_elsewhere calls:[bash <tree>/bin/gh-shim/gh pr view https://github.com/o/r/pull/7 --json state] gh pr view https://github.com/o/r/pull/7 --json state

```diff
-gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_elsewhere calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view https://github.com/o/r/pull/7 --json state

```diff
^
+gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_flaky calls:[bash <tree>/bin/gh-shim/gh pr view https://github.com/o/r/pull/7 --json state] gh pr view https://github.com/o/r/pull/7 --json state

```diff
-gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_flaky calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view https://github.com/o/r/pull/7 --json state

```diff
^
+gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_queue calls:[bash <tree>/bin/gh-shim/gh pr view https://github.com/o/r/pull/7 --json state] gh pr view https://github.com/o/r/pull/7 --json state

```diff
-gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_queue calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view https://github.com/o/r/pull/7 --json state

```diff
^
+gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_readers_code calls:[bash <tree>/bin/gh-shim/gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state] gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state

```diff
-gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state
```

## merge_readers_code calls:[bash <tree>/bin/swarm.sh merge https://github.com/ashourixyz/swarm-dev/pull/7] gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state

```diff
^
+gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state
```

## merge_readers_unprotected calls:[bash <tree>/bin/gh-shim/gh pr view https://github.com/o/r/pull/7 --json state] gh pr view https://github.com/o/r/pull/7 --json state

```diff
-gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_readers_unprotected calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view https://github.com/o/r/pull/7 --json state

```diff
^
+gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_red_main calls:[bash <tree>/bin/gh-shim/gh pr view https://github.com/o/r/pull/7 --json state] gh pr view https://github.com/o/r/pull/7 --json state

```diff
-gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_red_main calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view https://github.com/o/r/pull/7 --json state

```diff
^
+gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_union_resolved calls:[bash <tree>/bin/gh-shim/gh pr view https://github.com/o/r/pull/7 --json state] gh pr view https://github.com/o/r/pull/7 --json state

```diff
-gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_union_resolved calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view https://github.com/o/r/pull/7 --json state

```diff
^
+gh pr view https://github.com/o/r/pull/7 --json state
```

## reconcile_batch calls:[bash <tree>/bin/gh-shim/gh pr view https://github.com/o/one/pull/7 --json state] gh pr view https://github.com/o/one/pull/7 --json state

```diff
-gh pr view https://github.com/o/one/pull/7 --json state
```

## reconcile_batch calls:[bash <tree>/bin/gh-shim/gh pr view https://github.com/o/part/pull/2 --json state] gh pr view https://github.com/o/part/pull/2 --json state

```diff
-gh pr view https://github.com/o/part/pull/2 --json state
```

## reconcile_batch calls:[bash <tree>/bin/swarm.sh reconcile] gh pr view https://github.com/o/one/pull/7 --json state

```diff
^
+gh pr view https://github.com/o/one/pull/7 --json state
```

## reconcile_batch calls:[bash <tree>/bin/swarm.sh reconcile] gh pr view https://github.com/o/part/pull/2 --json state

```diff
^
+gh pr view https://github.com/o/part/pull/2 --json state
```

## reconcile_gone calls:[bash <tree>/bin/gh-shim/gh pr view https://github.com/o/r/pull/1 --json state] gh pr view https://github.com/o/r/pull/1 --json state

```diff
-gh pr view https://github.com/o/r/pull/1 --json state
```

## reconcile_gone calls:[bash <tree>/bin/gh-shim/gh pr view https://github.com/o/r/pull/2 --json state] gh pr view https://github.com/o/r/pull/2 --json state

```diff
-gh pr view https://github.com/o/r/pull/2 --json state
```

## reconcile_gone calls:[bash <tree>/bin/swarm.sh reconcile] gh pr view https://github.com/o/r/pull/1 --json state

```diff
^
+gh pr view https://github.com/o/r/pull/1 --json state
```

## reconcile_gone calls:[bash <tree>/bin/swarm.sh reconcile] gh pr view https://github.com/o/r/pull/2 --json state

```diff
^
+gh pr view https://github.com/o/r/pull/2 --json state
```

## reconcile_unread calls:[bash <tree>/bin/gh-shim/gh pr view https://github.com/o/r/pull/1 --json state] gh pr view https://github.com/o/r/pull/1 --json state

```diff
-gh pr view https://github.com/o/r/pull/1 --json state
```

## reconcile_unread calls:[bash <tree>/bin/swarm.sh reconcile] gh pr view https://github.com/o/r/pull/1 --json state

```diff
^
+gh pr view https://github.com/o/r/pull/1 --json state
```

## merge_queue_bad calls:[bash <tree>/bin/gh-shim/gh pr view https://github.com/o/r/pull/7 --json state] gh pr view https://github.com/o/r/pull/7 --json state

```diff
-gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_queue_bad calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view https://github.com/o/r/pull/7 --json state

```diff
^
+gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_grant_case calls:[bash <tree>/bin/gh-shim/gh pr view https://github.com/o/r/pull/7 --json state] gh pr view https://github.com/o/r/pull/7 --json state

```diff
-gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_grant_case calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view https://github.com/o/r/pull/7 --json state

```diff
^
+gh pr view https://github.com/o/r/pull/7 --json state
```
