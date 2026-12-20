---
story: board-worktree-guard
kind: fix
---

# story refuses a project that is a board PR's worktree

With SWARM_PROJECT naming a `<repo>-wt/_board-*` worktree, `swarm.sh story` read that worktree's copy of the board, which goes stale (#739).
The story entry now refuses it before it reads anything, naming the main checkout (internal/story's WorktreeGuard).
fx_story_board_worktree shows the refusal in place of the status line the tree before read from the worktree's board, on stderr and in the events.tsv line main logs.

## story_board_worktree stderr

```diff
-swarm: s is not status: ready
+swarm: story: <root>/proj-wt/_board-x is a board PR's worktree, whose board is a stale copy; run it from the main checkout <root>/proj (SWARM_PROJECT=<root>/proj)
```

## story_board_worktree file:<root>/proj-wt/_board-x/.swarm/events.tsv

```diff
-<time>	story	s	w:lead	s is not status: ready ~~ version=<version>
+<time>	story	s	w:lead	story: <root>/proj-wt/_board-x is a board PR's worktree, whose board is a stale copy; run it from the main checkout <root>/proj (SWARM_PROJECT=<root>/proj) ~~ version=<version>
```

