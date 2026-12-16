---
story: split-critic-seconds
kind: fix
---

# board-pr open counts a split critic as newer only in a later whole second

board-pr open (board_pr, bin/lib/lifecycle.sh) refuses a split whose `.swarm/<epic>/split-critic.json` is not newer than the board PR's worktree.
It compared the two with bash's `-nt`, which bash 3.2 reads in whole seconds and bash 5.1 and later in nanoseconds.
It now compares perl's whole-second stat of the two on every bash.
So on bash 5.1 and later, as CI runs it, a critic written later in the same second as the worktree is refused, where it used to pass.
fx_board_pr_split_same_second (tests/diff_fixtures_split_critic.sh) opens such a split.
The old tree passed the check and stopped at the `gh pr list` no stub answers; the new tree refuses it before any gh call.

## board_pr_split_same_second stderr

```diff
-diff_run: no stub answers this gh call, so it fails; a real gh is never run: gh pr list -R <root>/origin.git --head board/scope-big --state all --json state,url,headRefOid
-swarm: board-pr: gh cannot list the PRs on board/scope-big
+swarm: board-pr: big is split, but .swarm/big/split-critic.json is older than this board PR's worktree (an earlier draft's); start the split critic again
```

## board_pr_split_same_second files

```diff
-written <root>/proj/.swarm/gh-calls.tsv
```

## board_pr_split_same_second file:<root>/proj/.swarm/events.tsv

```diff
-<time>	board-pr:open	scope-big	-	board-pr: gh cannot list the PRs on board/scope-big ~~ version=<version>
+<time>	board-pr:open	scope-big	-	board-pr: big is split, but .swarm/big/split-critic.json is older than this board PR's worktree (an earlier draft's); start the split critic again ~~ version=<version>
```

## board_pr_split_same_second calls:fg

```diff
-gh pr list -R <root>/origin.git --head board/scope-big --state all --json state\,url\,headRefOid
```

tests/diff_fixtures_board_pr.sh's fx_board_pr_split, which board-pr-tests-outside added after this story merged, opens the same split in its step "a critic later than .git in the same second".
The tag run compares it with the old tree: there the step passed, pushed and opened the PR, and the next step's open made a second gh pr create; the new tree refuses it, so board/scope-big's tip and origin's stay at the start until the next step.

## board_pr_split stdout

```diff
 == a critic later than .git in the same second: board-pr open scope-big Split big <root>/body.md
-exit 0
-out: https://github.com/o/r/pull/9
-err: board-pr: scope-big is a plan PR: it needs one swarm.sh codex-review pass before it merges; skip it if you ran it
-event: board-pr:open scope-big ok
+exit 1
+err: swarm: board-pr: big is split, but .swarm/big/split-critic.json is older than this board PR's worktree (an earlier draft's); start the split critic again
+event: board-pr:open scope-big board-pr: big is split, but .swarm/big/split-critic.json is older than this board PR's worktree (an earlier draft's); start the split critic again
```

```diff
-  HEAD 47cffae6270213ed7b3085cddcccf53415f40463
+  HEAD 104113ad11c594b32851fc2917cdd89802c7d346
   branch refs/heads/board/scope-big
   
 origin:
-  47cffae6270213ed7b3085cddcccf53415f40463	refs/heads/board/scope-big
-split-pr: written
+split-pr: none
```

## board_pr_split file:<root>/proj/.swarm/events.tsv

```diff
 <time>	board-pr:open	scope-big	-	board-pr: big is split, but .swarm/big/split-critic.json is older than this board PR's worktree (an earlier draft's); start the split critic again ~~ version=<version>
 <time>	board-pr:open	scope-big	-	board-pr: big is split, but .swarm/big/split-critic.json is older than this board PR's worktree (an earlier draft's); start the split critic again ~~ version=<version>
-<time>	board-pr:open	scope-big	-	ok ~~ version=<version>
+<time>	board-pr:open	scope-big	-	board-pr: big is split, but .swarm/big/split-critic.json is older than this board PR's worktree (an earlier draft's); start the split critic again ~~ version=<version>
```

## board_pr_split file:<root>/proj/.swarm/gh-calls.tsv

```diff
^
 <time>	-	swarm.sh board-pr	pr list	graphql	-	0
 <time>	-	swarm.sh board-pr	pr create	graphql	-	0
 <time>	-	swarm.sh board-pr	pr list	graphql	-	0
-<time>	-	swarm.sh board-pr	pr create	graphql	-	0
-<time>	-	swarm.sh board-pr	pr list	graphql	-	0
```

## board_pr_split calls:fg

```diff
^
 gh pr list -R <root>/origin.git --head board/scope-big --state all --json state\,url\,headRefOid
 gh pr create -R <root>/origin.git --base main --head board/scope-big --title Split\ big --body-file <root>/body.md
 gh pr list -R <root>/origin.git --head board/scope-big --state all --json state\,url\,headRefOid
-gh pr create -R <root>/origin.git --base main --head board/scope-big --title Split\ big --body-file <root>/body.md
-gh pr list -R <root>/origin.git --head board/scope-big --state all --json state\,url\,headRefOid
```
