---
story: multi-repo-story-review
pr: 1704
kind: stage
---

# The story template says a story changes one repo

#1704 made `board-pr open` refuse a story whose `repo:` and `touches` name two repos, and added a line saying so to `templates/docs/stories/README.md`.
`swarm.sh init` copies that template into a new board, so the board's `stories/README.md` gains the two lines.
The three fixtures that run init are in tests/diff_fixtures_merge_rule.sh.

## merge_rule_init_origin file:<root>/proj/docs/stories/README.md

```diff
 worktree of `../<name>`, and the lead deletes the story file once that PR merges.
+A story changes one repo: a change in two repos is one story per repo, and `swarm.sh board-pr open`
+refuses a story whose `repo:` and `touches` name two.
```

## merge_rule_init_none file:<root>/proj/docs/stories/README.md

```diff
 worktree of `../<name>`, and the lead deletes the story file once that PR merges.
+A story changes one repo: a change in two repos is one story per repo, and `swarm.sh board-pr open`
+refuses a story whose `repo:` and `touches` name two.
```

## merge_rule_init_rule file:<root>/proj/docs/stories/README.md

```diff
 worktree of `../<name>`, and the lead deletes the story file once that PR merges.
+A story changes one repo: a change in two repos is one story per repo, and `swarm.sh board-pr open`
+refuses a story whose `repo:` and `touches` name two.
```
