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
