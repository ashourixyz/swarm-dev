---
story: board-pr-bounds
pr: 2278
kind: fix
---

# board-pr done's gh pr list moves from the shim's step to swarm.sh's

board-pr done reads the PRs on its branch in a pipeline, `gh pr list ... | json ...`, inside a command substitution.
The base tree ran gh as that pipeline's first element, so bash exec'd bin/gh-shim/gh there, and the run labels the step by the shim's argv.
This tree runs the call under within, a function, so bash forks a subshell for that element, which runs perl and then the shim; the run labels the step by that subshell's argv, swarm.sh's.
The call, its arguments and its place in the run are the same: only the step's label moves.

## board_pr_cycle calls:[bash <tree>/bin/gh-shim/gh pr list -R <root>/origin.git --head board/x --state all --json state,headRefOid] gh pr list -R <root>/origin.git --head board/x --state all --json state\,headRefOid

```diff
-gh pr list -R <root>/origin.git --head board/x --state all --json state\,headRefOid
```

## board_pr_cycle calls:[bash <tree>/bin/swarm.sh board-pr done x] gh pr list -R <root>/origin.git --head board/x --state all --json state\,headRefOid

```diff
^
+gh pr list -R <root>/origin.git --head board/x --state all --json state\,headRefOid
```

## board_pr_done_plan calls:[bash <tree>/bin/gh-shim/gh pr list -R <root>/origin.git --head board/finish-s --state all --json state,headRefOid] gh pr list -R <root>/origin.git --head board/finish-s --state all --json state\,headRefOid

```diff
-gh pr list -R <root>/origin.git --head board/finish-s --state all --json state\,headRefOid
```

## board_pr_done_plan calls:[bash <tree>/bin/gh-shim/gh pr list -R <root>/origin.git --head board/plan-h1 --state all --json state,headRefOid] gh pr list -R <root>/origin.git --head board/plan-h1 --state all --json state\,headRefOid

```diff
-gh pr list -R <root>/origin.git --head board/plan-h1 --state all --json state\,headRefOid
```

## board_pr_done_plan calls:[bash <tree>/bin/gh-shim/gh pr list -R <root>/origin.git --head board/plan-h2 --state all --json state,headRefOid] gh pr list -R <root>/origin.git --head board/plan-h2 --state all --json state\,headRefOid

```diff
-gh pr list -R <root>/origin.git --head board/plan-h2 --state all --json state\,headRefOid
```

## board_pr_done_plan calls:[bash <tree>/bin/gh-shim/gh pr list -R <root>/origin.git --head board/plan-h3 --state all --json state,headRefOid] gh pr list -R <root>/origin.git --head board/plan-h3 --state all --json state\,headRefOid

```diff
-gh pr list -R <root>/origin.git --head board/plan-h3 --state all --json state\,headRefOid
```

## board_pr_done_plan calls:[bash <tree>/bin/swarm.sh board-pr done finish-s] gh pr list -R <root>/origin.git --head board/finish-s --state all --json state\,headRefOid

```diff
^
+gh pr list -R <root>/origin.git --head board/finish-s --state all --json state\,headRefOid
```

## board_pr_done_plan calls:[bash <tree>/bin/swarm.sh board-pr done plan-h1] gh pr list -R <root>/origin.git --head board/plan-h1 --state all --json state\,headRefOid

```diff
^
+gh pr list -R <root>/origin.git --head board/plan-h1 --state all --json state\,headRefOid
```

## board_pr_done_plan calls:[bash <tree>/bin/swarm.sh board-pr done plan-h2] gh pr list -R <root>/origin.git --head board/plan-h2 --state all --json state\,headRefOid

```diff
^
+gh pr list -R <root>/origin.git --head board/plan-h2 --state all --json state\,headRefOid
```

## board_pr_done_plan calls:[bash <tree>/bin/swarm.sh board-pr done plan-h3] gh pr list -R <root>/origin.git --head board/plan-h3 --state all --json state\,headRefOid

```diff
^
+gh pr list -R <root>/origin.git --head board/plan-h3 --state all --json state\,headRefOid
```

## board_pr_refusals calls:[bash <tree>/bin/gh-shim/gh pr list -R <root>/origin.git --head board/x --state all --json state,headRefOid] gh pr list -R <root>/origin.git --head board/x --state all --json state\,headRefOid

```diff
-gh pr list -R <root>/origin.git --head board/x --state all --json state\,headRefOid
```

## board_pr_refusals calls:[bash <tree>/bin/gh-shim/gh pr list -R <root>/origin.git --head board/x --state all --json state,headRefOid] gh pr list -R <root>/origin.git --head board/x --state all --json state\,headRefOid #2

```diff
-gh pr list -R <root>/origin.git --head board/x --state all --json state\,headRefOid
```

## board_pr_refusals calls:[bash <tree>/bin/swarm.sh board-pr done x] gh pr list -R <root>/origin.git --head board/x --state all --json state\,headRefOid

```diff
^
+gh pr list -R <root>/origin.git --head board/x --state all --json state\,headRefOid
```

## board_pr_refusals calls:[bash <tree>/bin/swarm.sh board-pr done x] gh pr list -R <root>/origin.git --head board/x --state all --json state\,headRefOid #2

```diff
^
+gh pr list -R <root>/origin.git --head board/x --state all --json state\,headRefOid
```
