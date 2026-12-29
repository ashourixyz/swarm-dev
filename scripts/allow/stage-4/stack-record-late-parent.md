---
story: stack-record-late-parent
kind: stage
---

# The guard's refusal names depends_on

The guard lets a builder merge a parent that a merged board edit gave its story's `depends_on` after the story started.
So the refusal of another story's branch names `depends_on` beside the Stacked line and the restack nudge.

## guard_story_merge stderr

```diff
-merge-guard: blocked (merge of another story's branch). story/p is another story's branch, and neither a Stacked line in swarm.sh status nor a restack nudge named it for story/x: merge it only when one of them says to. A parent's code reaches your branch through its own PR, and an unmerged parent's branch merged in holds the dropped-lines check until that parent merges.
+merge-guard: blocked (merge of another story's branch). story/p is another story's branch, and neither a Stacked line in swarm.sh status nor a restack nudge named it for story/x, nor does its story's depends_on on the base: merge it only when one of them does. A parent's code reaches your branch through its own PR, and an unmerged parent's branch merged in holds the dropped-lines check until that parent merges.
```

## guard_story_merge_outside stderr

```diff
-merge-guard: blocked (merge of another story's branch). story/p is another story's branch, and neither a Stacked line in swarm.sh status nor a restack nudge named it for story/x: merge it only when one of them says to. A parent's code reaches your branch through its own PR, and an unmerged parent's branch merged in holds the dropped-lines check until that parent merges.
+merge-guard: blocked (merge of another story's branch). story/p is another story's branch, and neither a Stacked line in swarm.sh status nor a restack nudge named it for story/x, nor does its story's depends_on on the base: merge it only when one of them does. A parent's code reaches your branch through its own PR, and an unmerged parent's branch merged in holds the dropped-lines check until that parent merges.
```
