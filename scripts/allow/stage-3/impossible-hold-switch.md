---
story: impossible-hold-switch
kind: stage
---

# The impossible block runs in Go

`swarm.sh _impossible-story` now runs the binary (internal/leadblock's Impossible), and close calls Impossible in-process where it used to bridge to the bash arm.
Every close and lead-block fixture prints, exits and writes what it did, but for the one here.

- impossible_story_body runs the binary's `_impossible-story` alone, and only on a tree with bin/ported/_impossible-story.
  On a tree without it, it runs nothing, as tests/diff_fixtures_lead_block.sh's lbk_body says, so against such a tree the whole run is new: the line it prints, the story's state file and its block.
  fx_lead_block_impossible runs the same block through `swarm.sh close` on both trees, with no difference.

## impossible_story_body stdout

```diff
^
+impossible: ib is kind: lead now, for the lead to re-scope or drop
```

## impossible_story_body files

```diff
^
+written <root>/proj/.swarm/board-state/stories/ib
+written <root>/proj/.swarm/escalated/ib
```

## impossible_story_body file:<root>/proj/.swarm/board-state/stories/ib

```diff
^
+kind: lead
+kind@base: code
+escalated_from: code
+escalated_from@base:
```

## impossible_story_body file:<root>/proj/.swarm/escalated/ib

```diff
^
+**Impossible.** The builder replied `IMPOSSIBLE:`, and this build was not counted as an attempt. No agent builds this story until the lead decides, then tells the user what it chose and why:
+
+- Re-scope its **Done when** (the judge called it impossible from the builder's session), then run `swarm.sh reset ib <reason>`, which puts its kind back so it is built again. When the board is in the story's repo, a builder reads the story from the branch it starts from: merge the re-scope as a board PR first, then reset and pull the board in one go.
+- Or drop it: run `swarm.sh drop ib <reason>`, which takes this story off the board, and commit the change in a board PR.
+
+The attempts' PRs:
+
+- https://github.com/o/proj/pull/1
```
