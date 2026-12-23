---
story: escalate-hold-switch
kind: stage
---

# The escalated block runs in Go

escalate_story's rules now run in the binary (internal/leadblock's Escalate), which close calls in process, and the `_escalate-story` entry (cmd/swarm/escalate_story.go) takes the place of its bash arm.
Every close and lead-block fixture prints, exits, writes and calls what it did, fx_lead_block_escalated and fx_lead_block_no_kind among them, but for the one here.

- escalate_story_body runs the binary's `_escalate-story` alone, and only on a tree with bin/ported/_escalate-story.
  On a tree without it, it runs nothing, as tests/diff_fixtures_lead_block.sh's lbk_body says, so against such a tree the whole run is new: its line, the story's state and block, and its escalated line.
  fx_lead_block_escalated's close of ea writes a block, state and line of the same shape through swarm.sh on both trees, with no difference.

## escalate_story_body stdout

```diff
^
+escalated: eb is kind: lead now, for the lead to reset or drop
```

## escalate_story_body files

```diff
^
+written <root>/proj/.swarm/board-state/stories/eb
+written <root>/proj/.swarm/escalated/eb
+written <root>/proj/.swarm/events.tsv
```

## escalate_story_body file:<root>/proj/.swarm/board-state/stories/eb

```diff
^
+kind: lead
+kind@base: code
+escalated_from: code
+escalated_from@base:
```

## escalate_story_body file:<root>/proj/.swarm/escalated/eb

```diff
^
+**Escalated.** Attempt 1, built on Fable, failed, so no agent builds this story until the lead decides, then tells the user what it chose and why:
+
+- Re-scope the story, then run `swarm.sh reset eb <reason>`, which puts back `kind: code` while it still says `kind: lead` (a kind you set yourself stays), and clears `attempts:`. When the board is in the story's repo, a builder reads the story from the branch it starts from: merge the re-scope as a board PR first, then reset and pull the board in one go. At most one reset per story: after a second failed escalate build, drop it.
+- Or drop it: run `swarm.sh drop eb <reason>`, which takes this story off the board, and commit the change in a board PR.
+
+The attempts' PRs:
+
+- https://github.com/o/proj/pull/1
```

## escalate_story_body file:<root>/proj/.swarm/events.tsv

```diff
^
+<time>	escalated	eb	w:lead	ok (attempts 1, 1 PRs) ~~ version=<version>
```

same impossible_story_body
same held_story_body
