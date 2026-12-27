---
story: gh-env-go
kind: stage
---

# The binary sets the gh shim's variables

The binary now puts bin/gh-shim first on PATH and sets SWARM_GH_LOG, SWARM_GH_VIA and SWARM_WORKFLOW_CACHE for all it starts (mainGhEnv in cmd/swarm/main_gh_env.go, internal/ghenv), where bin/swarm.sh exported them before it ran the binary.
A run through swarm.sh sees the same values on both trees, as fx_gh_env shows.

The fixtures here run the binary straight, or with a frame of their own, with SWARMDEV_PROJECT set and none of the four.
So on the old tree their gh calls went past the shim, and on the new one the shim logs each call to the project's .swarm/gh-calls.tsv, with the entry's name as its via.
That file is the only difference: each fixture makes the same calls, and prints and exits the same.
fx_handover_body copies the log too, as handover copies every record it lists.

## base_ci_body files

```diff
^
+written <root>/body/.swarm/gh-calls.tsv
```

## base_ci_body file:<root>/body/.swarm/gh-calls.tsv

```diff
^
+<time>	-	swarm.sh base-pr-now	pr view	graphql	-	0
+<time>	-	swarm.sh base-pr-now	pr view	graphql	-	1
+<time>	-	swarm.sh base-pr-now	pr view	graphql	-	0
+<time>	-	swarm.sh base-pr-now	pr view	graphql	-	0
+<time>	-	swarm.sh base-pr-now	pr view	graphql	-	0
+<time>	-	swarm.sh base-ci	api graphql	graphql	-	1
+<time>	-	swarm.sh base-ci	pr view	graphql	-	0
+<time>	-	swarm.sh base-ci	api graphql	graphql	-	1
+<time>	-	swarm.sh base-ci	api repos/o/r/commits/:id/check-runs	rest	paginate	0
+<time>	-	swarm.sh base-ci	api repos/o/r/commits/:id/status	rest	paginate	0
```

## board_pr_body files

```diff
 written <root>/proj/.swarm/big/split-pr
+written <root>/proj/.swarm/gh-calls.tsv
```

## board_pr_body file:<root>/proj/.swarm/gh-calls.tsv

```diff
^
+<time>	-	swarm.sh board-pr	pr list	graphql	-	0
+<time>	-	swarm.sh board-pr	pr create	graphql	-	0
+<time>	-	swarm.sh board-pr	pr list	graphql	-	0
+<time>	-	swarm.sh board-pr	pr create	graphql	-	0
+<time>	-	swarm.sh board-pr	pr list	graphql	-	0
```

## ci_red_scan_body files

```diff
 written <root>/gh.log
+written <root>/proj/.swarm/gh-calls.tsv
```

## ci_red_scan_body file:<root>/proj/.swarm/gh-calls.tsv

```diff
^
+<time>	-	swarm.sh ci-red-scan	api repos/o/r/commits/:id	rest	-	1
+<time>	-	swarm.sh ci-red-scan	api repos/o/r/commits/:id/check-runs	rest	paginate	0
+<time>	-	swarm.sh ci-red-scan	api repos/o/r/commits/:id/status	rest	paginate	0
```

## fix_main_body files

```diff
^
+written <root>/body/.swarm/gh-calls.tsv
```

## fix_main_body file:<root>/body/.swarm/gh-calls.tsv

```diff
^
+<time>	-	swarm.sh fix-main	repo view	graphql	-	0
+<time>	-	swarm.sh fix-main	api repos/o/r/commits/main	rest	-	0
+<time>	-	swarm.sh fix-main	api repos/o/r/commits/:id/check-runs	rest	paginate	0
+<time>	-	swarm.sh fix-main	api repos/o/r/commits/:id/status	rest	paginate	0
+<time>	-	swarm.sh fix-main	api repos/o/r/commits/:id	rest	paginate	0
+<time>	-	swarm.sh fix-main	api repos/o/r/rules/branches/main	rest	paginate	0
+<time>	-	swarm.sh fix-main	api repos/o/r/branches/main/protection	rest	-	1
+<time>	-	swarm.sh fix-main	api repos/o/r/actions/runs	rest	paginate	0
+<time>	-	swarm.sh fix-main	api repos/o/r/commits/:id/check-runs	rest	paginate	0
+<time>	-	swarm.sh fix-main	api repos/o/r/commits/:id/status	rest	paginate	0
+<time>	-	swarm.sh fix-main	api repos/o/r/rules/branches/main	rest	paginate	0
+<time>	-	swarm.sh fix-main	api repos/o/r/branches/main/protection	rest	-	1
+<time>	-	swarm.sh fix-main	run view	rest	-	0
+<time>	-	swarm.sh fix-main	run view	rest	-	0
+<time>	-	swarm.sh fix-main	repo view	graphql	-	0
```

## handover_body files

```diff
 written <root>/h/swarm/versions/review-s1
+written <root>/proj/.swarm/gh-calls.tsv
```

## handover_body file:<root>/h/swarm/gh-calls.tsv

```diff
 gh-calls.tsv
+<time>	-	swarm.sh handover	pr list	graphql	-	0
```

## handover_body file:<root>/proj/.swarm/gh-calls.tsv

```diff
^
+gh-calls.tsv
+<time>	-	swarm.sh handover	pr list	graphql	-	0
```

## reader_contents_body files

```diff
^
+written <root>/proj/.swarm/gh-calls.tsv
```

## reader_contents_body file:<root>/proj/.swarm/gh-calls.tsv

```diff
^
+<time>	-	swarm.sh reader	api ?	rest	-	0
```

## reader_release_body files

```diff
^
+written <root>/proj/.swarm/gh-calls.tsv
```

## reader_release_body file:<root>/proj/.swarm/gh-calls.tsv

```diff
^
+<time>	-	swarm.sh reader	api repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json	rest	-	0
+<time>	-	swarm.sh reader	api repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json	rest	-	0
+<time>	-	swarm.sh reader	pr view	graphql	-	0
+<time>	-	swarm.sh reader	api repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json	rest	-	0
+<time>	-	swarm.sh reader	api repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json	rest	-	0
+<time>	-	swarm.sh reader	pr view	graphql	-	0
```

## release_upgrade_body files

```diff
^
+written <root>/proj/.swarm/gh-calls.tsv
```

## release_upgrade_body file:<root>/proj/.swarm/gh-calls.tsv

```diff
^
+<time>	-	swarm.sh release-upgrade	api repos/ashourixyz/swarm-dev/git/ref/tags/:id	rest	-	0
+<time>	-	swarm.sh release-upgrade	api repos/ashourixyz/swarm-dev/releases/tags/:id	rest	-	0
+<time>	-	swarm.sh release-upgrade	api repos/ashourixyz/swarm-dev/git/ref/heads/prerelease	rest	-	0
+<time>	-	swarm.sh release-upgrade	api repos/ashourixyz/swarm-dev/git/ref/tags/:id	rest	-	0
```

## review_red_scan_body files

```diff
 written <root>/gh.log
+written <root>/proj/.swarm/gh-calls.tsv
```

## review_red_scan_body file:<root>/proj/.swarm/gh-calls.tsv

```diff
^
+<time>	-	swarm.sh review-red-scan	pr view	graphql	-	0
+<time>	-	swarm.sh review-red-scan	repo view	graphql	-	0
+<time>	-	swarm.sh review-red-scan	api repos/o/r/commits/:id	rest	-	1
+<time>	-	swarm.sh review-red-scan	api repos/o/r/commits/:id/check-runs	rest	paginate	0
+<time>	-	swarm.sh review-red-scan	api repos/o/r/commits/:id/status	rest	paginate	0
```

## tidy_worktrees_body files

```diff
 deleted <root>/proj-wt/gone/docs/stories/aboard.md
+written <root>/proj/.swarm/gh-calls.tsv
```

## tidy_worktrees_body file:<root>/proj/.swarm/gh-calls.tsv

```diff
^
+<time>	-	swarm.sh tidy	pr list	graphql	-	0
```
