---
story: board-pr-switch
kind: stage
---

# board-pr done's gh pr list runs in the foreground

board-pr runs in the binary now, and its bash is gone.
board-pr done read the PRs on its branch in a pipeline, `within ... gh pr list ... | json ...`, so bash forked a subshell for gh, and the run put the call in a step of its own.
The binary starts gh itself and waits on it, so the call is on the foreground path.
The call, its arguments and its place among the others are the same, and so is all that each step prints, exits with and writes.

## board_pr_cycle calls:fg

```diff
 gh pr create -R <root>/origin.git --base main --head board/x --title Board\ edit --body-file <root>/body.md
 gh pr list -R <root>/origin.git --head board/x --state all --json state\,url\,headRefOid
+gh pr list -R <root>/origin.git --head board/x --state all --json state\,headRefOid
```

## board_pr_cycle calls:[bash <tree>/bin/swarm.sh board-pr done x] gh pr list -R <root>/origin.git --head board/x --state all --json state\,headRefOid

```diff
-gh pr list -R <root>/origin.git --head board/x --state all --json state\,headRefOid
```

## board_pr_refusals calls:fg

```diff
+gh pr list -R <root>/origin.git --head board/x --state all --json state\,headRefOid
+gh pr list -R <root>/origin.git --head board/x --state all --json state\,headRefOid
 gh pr list -R <root>/origin.git --head board/n --state all --json state\,url\,headRefOid
```

## board_pr_refusals calls:[bash <tree>/bin/swarm.sh board-pr done x] gh pr list -R <root>/origin.git --head board/x --state all --json state\,headRefOid

```diff
-gh pr list -R <root>/origin.git --head board/x --state all --json state\,headRefOid
```

## board_pr_refusals calls:[bash <tree>/bin/swarm.sh board-pr done x] gh pr list -R <root>/origin.git --head board/x --state all --json state\,headRefOid #2

```diff
-gh pr list -R <root>/origin.git --head board/x --state all --json state\,headRefOid
```

## board_pr_done_plan calls:fg

```diff
 gh pr create -R <root>/origin.git --base main --head board/plan-h1 --title Plan --body-file <root>/body.md
+gh pr list -R <root>/origin.git --head board/plan-h1 --state all --json state\,headRefOid
```

## board_pr_done_plan calls:fg

```diff
 gh pr create -R <root>/origin.git --base main --head board/plan-h2 --title Plan --body-file <root>/body.md
+gh pr list -R <root>/origin.git --head board/plan-h2 --state all --json state\,headRefOid
```

## board_pr_done_plan calls:fg

```diff
 gh pr create -R <root>/origin.git --base main --head board/plan-h3 --title Plan --body-file <root>/body.md
+gh pr list -R <root>/origin.git --head board/plan-h3 --state all --json state\,headRefOid
```

## board_pr_done_plan calls:fg

```diff
 gh pr create -R <root>/origin.git --base main --head board/finish-s --title Plan --body-file <root>/body.md
+gh pr list -R <root>/origin.git --head board/finish-s --state all --json state\,headRefOid
```

## board_pr_done_plan calls:[bash <tree>/bin/swarm.sh board-pr done finish-s] gh pr list -R <root>/origin.git --head board/finish-s --state all --json state\,headRefOid

```diff
-gh pr list -R <root>/origin.git --head board/finish-s --state all --json state\,headRefOid
```

## board_pr_done_plan calls:[bash <tree>/bin/swarm.sh board-pr done plan-h1] gh pr list -R <root>/origin.git --head board/plan-h1 --state all --json state\,headRefOid

```diff
-gh pr list -R <root>/origin.git --head board/plan-h1 --state all --json state\,headRefOid
```

## board_pr_done_plan calls:[bash <tree>/bin/swarm.sh board-pr done plan-h2] gh pr list -R <root>/origin.git --head board/plan-h2 --state all --json state\,headRefOid

```diff
-gh pr list -R <root>/origin.git --head board/plan-h2 --state all --json state\,headRefOid
```

## board_pr_done_plan calls:[bash <tree>/bin/swarm.sh board-pr done plan-h3] gh pr list -R <root>/origin.git --head board/plan-h3 --state all --json state\,headRefOid

```diff
-gh pr list -R <root>/origin.git --head board/plan-h3 --state all --json state\,headRefOid
```
