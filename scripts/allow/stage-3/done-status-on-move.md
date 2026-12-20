---
story: done-status-on-move
pr: 2109
kind: fix
---

# A story file that moves to done/ says status: done

On a board outside a git repo, a finished item's file moves into done/ beside it, and the move now writes `status: done` into its front matter.
Before, the file moved as it was, so a dropped or merged story kept its old status there once its state file went.
fx_state_drop (tests/diff_fixtures_state_drop.sh) drops an escalated story, whose file says `status: ready`, on such a board, so its moved file changes in one line.

The hunk is diff-run's own, from the tag run on the PR that added fx_state_drop.

## state_drop file:<root>/board/stories/done/s.md

```diff
 ---
-status: ready
+status: done
 kind: code
```

fx_finish and fx_finish_body (tests/diff_fixtures_finish.sh) finish a story, an epic and an HLD on such a board, so each moved file changes in its status line too.
These hunks are diff-run's own, from the tag run on the finish-port PR that added those fixtures.

## finish file:<root>/q/board/epics/done/e.md

```diff
 ---
-status: active
+status: done
 ---
```

## finish file:<root>/q/board/hld/done/h.md

```diff
 ---
-status: agreed
+status: done
 planned: [e9]
```

## finish file:<root>/q/board/stories/done/s.md

```diff
 ---
-status: review
+status: done
 kind: code
```

## finish_body file:<root>/board/stories/done/s.md

```diff
 ---
-status: review
+status: done
 kind: code
```

fx_drop and fx_drop_body (tests/diff_fixtures_drop.sh, added after this story merged) drop an escalated story on such a board too, so the tag run against a tag before this story covers each moved file here.

## drop file:<root>/q/board/stories/done/esc.md

```diff
-status: ready
+status: done
```

## drop_body file:<root>/board/stories/done/s.md

```diff
-status: ready
+status: done
```
