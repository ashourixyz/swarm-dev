---
story: merge-red-base-bash
kind: fix
---

# swarm.sh merge reads the base's head before a story PR's merge

Right before a story PR's merge or enqueue, merge reads the base's head (`gh api --jq .sha repos/<repo>/commits/<base>`) and that head's check runs and statuses (ci_gate base), and refuses while it reads red.
merge_fixture.sh's base head is 7777777, with no check run or status yet: it reads pending, so each of these fixtures merges as before, after three more gh reads.
The stub counts each read in a `.n` file, so the run writes three more of them.
merge_red_main's reconcile read the base's head once before, so its count goes from 1 to 2.
dropped_merge_own_story's own gh stub answers the base's head the same way, as 7777777 with no check run or status, and counts no reads.
So does that stub in each later dropped fixture whose merge reaches gh pr merge (tests/diff_fixtures_dropped.sh).
The merge_base_* fixtures that merge (tests/diff_fixtures_merge_base.sh, added after this story merged) make the same three reads, so the tag run against a tag before this story covers them here.
merge_union_resolved (tests/diff_fixtures_merge_union.sh, added after this story merged) makes the same three reads, so the tag run against a tag before this story covers them here.
merge_flaky (tests/diff_fixtures_fix_main.sh, added after this story merged) makes the same three reads, so the tag run against a tag before this story covers them here.
merge_reconcile_fail (tests/diff_fixtures_merge_after.sh, added after this story merged) makes them too.
The merge routes fixtures (tests/diff_fixtures_merge_routes.sh, added after this story merged) cross the same change, so the tag run against a tag before this story covers it here.
merge_red_base (tests/diff_fixtures_merge_routes.sh, added by merge-refuse-red-base) reads main red at 7777777 on lint, so it refuses where a tag before this story merges, and makes none of the merge's later reads.

## merge_base_board_other files

```diff
 written <root>/fx/3333333333333333333333333333333333333333.status.n
+written <root>/fx/7777777777777777777777777777777777777777.checks.n
+written <root>/fx/7777777777777777777777777777777777777777.status.n
```

```diff
 written <root>/fx/commit.3333333333333333333333333333333333333333.n
+written <root>/fx/commit.main.n
```

## merge_base_board_other file:<root>/fx/7777777777777777777777777777777777777777.checks.n

```diff
^
+1
```

## merge_base_board_other file:<root>/fx/7777777777777777777777777777777777777777.status.n

```diff
^
+1
```

## merge_base_board_other file:<root>/fx/commit.main.n

```diff
^
+1
```

## merge_base_board_other file:<root>/gh.log

```diff
 api repos/o/other/compare/3333333333333333333333333333333333333333...main
+api --jq .sha repos/o/other/commits/main
+api --paginate repos/o/other/commits/7777777777777777777777777777777777777777/check-runs?per_page=100
+api --paginate repos/o/other/commits/7777777777777777777777777777777777777777/status?per_page=100
```

## merge_base_board_other file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	pr view	graphql	-	0
 <time>	-	swarm.sh merge	api repos/o/other/compare/:id	rest	-	0
+<time>	-	swarm.sh merge	api repos/o/other/commits/main	rest	-	0
+<time>	-	swarm.sh merge	api repos/o/other/commits/:id/check-runs	rest	paginate	0
+<time>	-	swarm.sh merge	api repos/o/other/commits/:id/status	rest	paginate	0
 <time>	-	swarm.sh merge	pr merge	graphql	-	0
```

## merge_base_board_other calls:fg

```diff
 gh api repos/o/other/compare/3333333333333333333333333333333333333333...main
+gh api --jq .sha repos/o/other/commits/main
+gh api --paginate repos/o/other/commits/7777777777777777777777777777777777777777/check-runs\?per_page=100
+gh api --paginate repos/o/other/commits/7777777777777777777777777777777777777777/status\?per_page=100
```

## merge_base_board_own files

```diff
 written <root>/fx/1111111111111111111111111111111111111111.status.n
+written <root>/fx/7777777777777777777777777777777777777777.checks.n
+written <root>/fx/7777777777777777777777777777777777777777.status.n
```

```diff
 written <root>/fx/branch.n
+written <root>/fx/commit.main.n
```

## merge_base_board_own file:<root>/fx/7777777777777777777777777777777777777777.checks.n

```diff
^
+1
```

## merge_base_board_own file:<root>/fx/7777777777777777777777777777777777777777.status.n

```diff
^
+1
```

## merge_base_board_own file:<root>/fx/commit.main.n

```diff
^
+1
```

## merge_base_board_own file:<root>/gh.log

```diff
 repo view <root>/origin.git --json nameWithOwner
+api --jq .sha repos/o/r/commits/main
+api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs?per_page=100
+api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status?per_page=100
```

## merge_base_board_own file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api repos/o/r/compare/:id	rest	-	0
 <time>	-	swarm.sh merge	repo view	graphql	-	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/main	rest	-	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/:id/check-runs	rest	paginate	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/:id/status	rest	paginate	0
```

## merge_base_board_own calls:fg

```diff
 gh repo view <root>/origin.git --json nameWithOwner
+gh api --jq .sha repos/o/r/commits/main
+gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs\?per_page=100
+gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status\?per_page=100
```

## merge_base_pulled files

```diff
 written <root>/fx/4bcf0e0d0fd173b23ed0c6adb9f8095851a749af.status.n
+written <root>/fx/7777777777777777777777777777777777777777.checks.n
+written <root>/fx/7777777777777777777777777777777777777777.status.n
```

```diff
 written <root>/fx/commit.4bcf0e0d0fd173b23ed0c6adb9f8095851a749af.n
+written <root>/fx/commit.main.n
```

## merge_base_pulled file:<root>/fx/7777777777777777777777777777777777777777.checks.n

```diff
^
+1
```

## merge_base_pulled file:<root>/fx/7777777777777777777777777777777777777777.status.n

```diff
^
+1
```

## merge_base_pulled file:<root>/fx/commit.main.n

```diff
^
+1
```

## merge_base_pulled file:<root>/gh.log

```diff
 api repos/o/r/compare/4bcf0e0d0fd173b23ed0c6adb9f8095851a749af...main
+api --jq .sha repos/o/r/commits/main
+api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs?per_page=100
+api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status?per_page=100
```

## merge_base_pulled file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	pr view	graphql	-	0
 <time>	-	swarm.sh merge	api repos/o/r/compare/:id	rest	-	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/main	rest	-	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/:id/check-runs	rest	paginate	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/:id/status	rest	paginate	0
 <time>	-	swarm.sh merge	pr merge	graphql	-	0
```

## merge_base_pulled calls:fg

```diff
 gh api repos/o/r/compare/4bcf0e0d0fd173b23ed0c6adb9f8095851a749af...main
+gh api --jq .sha repos/o/r/commits/main
+gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs\?per_page=100
+gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status\?per_page=100
```

## merge_base_second_round files

```diff
 written <root>/fx/4444444444444444444444444444444444444444.status.n
+written <root>/fx/7777777777777777777777777777777777777777.checks.n
+written <root>/fx/7777777777777777777777777777777777777777.status.n
```

```diff
 written <root>/fx/commit.4444444444444444444444444444444444444444.n
+written <root>/fx/commit.main.n
```

## merge_base_second_round file:<root>/fx/7777777777777777777777777777777777777777.checks.n

```diff
^
+1
```

## merge_base_second_round file:<root>/fx/7777777777777777777777777777777777777777.status.n

```diff
^
+1
```

## merge_base_second_round file:<root>/fx/commit.main.n

```diff
^
+1
```

## merge_base_second_round file:<root>/gh.log

```diff
 api repos/o/r/compare/4444444444444444444444444444444444444444...main
+api --jq .sha repos/o/r/commits/main
+api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs?per_page=100
+api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status?per_page=100
```

## merge_base_second_round file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api repos/o/r/actions/workflows	rest	paginate	0
 <time>	-	swarm.sh merge	api repos/o/r/compare/:id	rest	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
 <time>	-	swarm.sh merge	api repos/o/r/compare/:id	rest	-	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/main	rest	-	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/:id/check-runs	rest	paginate	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/:id/status	rest	paginate	0
```

## merge_base_second_round calls:fg

```diff
 gh api repos/o/r/compare/4444444444444444444444444444444444444444...main
+gh api --jq .sha repos/o/r/commits/main
+gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs\?per_page=100
+gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status\?per_page=100
```

## merge_direct files

```diff
 written <root>/fx/1111111111111111111111111111111111111111.status.n
+written <root>/fx/7777777777777777777777777777777777777777.checks.n
+written <root>/fx/7777777777777777777777777777777777777777.status.n
```

```diff
 written <root>/fx/branch.n
+written <root>/fx/commit.main.n
```

## merge_direct file:<root>/fx/7777777777777777777777777777777777777777.checks.n

```diff
^
+1
```

## merge_direct file:<root>/fx/7777777777777777777777777777777777777777.status.n

```diff
^
+1
```

## merge_direct file:<root>/fx/commit.main.n

```diff
^
+1
```

## merge_direct file:<root>/gh.log

```diff
 api repos/o/r/compare/1111111111111111111111111111111111111111...main
+api --jq .sha repos/o/r/commits/main
+api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs?per_page=100
+api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status?per_page=100
```

## merge_direct file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	pr view	graphql	-	0
 <time>	-	swarm.sh merge	api repos/o/r/compare/:id	rest	-	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/main	rest	-	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/:id/check-runs	rest	paginate	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/:id/status	rest	paginate	0
```

## merge_direct calls:fg

```diff
 gh api repos/o/r/compare/1111111111111111111111111111111111111111...main
+gh api --jq .sha repos/o/r/commits/main
+gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs\?per_page=100
+gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status\?per_page=100
```

## merge_queue files

```diff
 written <root>/fx/1111111111111111111111111111111111111111.status.n
+written <root>/fx/7777777777777777777777777777777777777777.checks.n
+written <root>/fx/7777777777777777777777777777777777777777.status.n
```

```diff
 written <root>/fx/branch.n
+written <root>/fx/commit.main.n
```

## merge_queue file:<root>/fx/7777777777777777777777777777777777777777.checks.n

```diff
^
+1
```

## merge_queue file:<root>/fx/7777777777777777777777777777777777777777.status.n

```diff
^
+1
```

## merge_queue file:<root>/fx/commit.main.n

```diff
^
+1
```

## merge_queue file:<root>/gh.log

```diff
 pr view 7 --repo o/r --json state
+api --jq .sha repos/o/r/commits/main
+api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs?per_page=100
+api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status?per_page=100
```

## merge_queue file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	pr view	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/main	rest	-	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/:id/check-runs	rest	paginate	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/:id/status	rest	paginate	0
```

## merge_queue calls:fg

```diff
 gh pr view 7 --repo o/r --json state
+gh api --jq .sha repos/o/r/commits/main
+gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs\?per_page=100
+gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status\?per_page=100
```

## merge_red_main files

```diff
 written <root>/fx/1111111111111111111111111111111111111111.status.n
+written <root>/fx/7777777777777777777777777777777777777777.checks.n
```

```diff
 written <root>/fx/7777777777777777777777777777777777777777.runs.n
+written <root>/fx/7777777777777777777777777777777777777777.status.n
```

## merge_red_main file:<root>/fx/7777777777777777777777777777777777777777.checks.n

```diff
^
+1
```

## merge_red_main file:<root>/fx/7777777777777777777777777777777777777777.status.n

```diff
^
+1
```

## merge_red_main file:<root>/fx/commit.main.n

```diff
-1
+2
```

## merge_red_main file:<root>/gh.log

```diff
 api repos/o/r/compare/1111111111111111111111111111111111111111...main
+api --jq .sha repos/o/r/commits/main
+api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs?per_page=100
+api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status?per_page=100
```

## merge_red_main file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	pr view	graphql	-	0
 <time>	-	swarm.sh merge	api repos/o/r/compare/:id	rest	-	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/main	rest	-	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/:id/check-runs	rest	paginate	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/:id/status	rest	paginate	0
```

## merge_red_main calls:fg

```diff
 gh api repos/o/r/compare/1111111111111111111111111111111111111111...main
+gh api --jq .sha repos/o/r/commits/main
+gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs\?per_page=100
+gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status\?per_page=100
```

## merge_readers_code files

```diff
 written <root>/fx/1111111111111111111111111111111111111111.status.n
+written <root>/fx/7777777777777777777777777777777777777777.checks.n
+written <root>/fx/7777777777777777777777777777777777777777.status.n
```

```diff
 written <root>/fx/branch.n
+written <root>/fx/commit.main.n
```

## merge_readers_code file:<root>/fx/7777777777777777777777777777777777777777.checks.n

```diff
^
+1
```

## merge_readers_code file:<root>/fx/7777777777777777777777777777777777777777.status.n

```diff
^
+1
```

## merge_readers_code file:<root>/fx/commit.main.n

```diff
^
+1
```

## merge_readers_code file:<root>/gh.log

```diff
 api repos/ashourixyz/swarm-dev/compare/1111111111111111111111111111111111111111...main
+api --jq .sha repos/ashourixyz/swarm-dev/commits/main
+api --paginate repos/ashourixyz/swarm-dev/commits/7777777777777777777777777777777777777777/check-runs?per_page=100
+api --paginate repos/ashourixyz/swarm-dev/commits/7777777777777777777777777777777777777777/status?per_page=100
```

## merge_readers_code file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	pr view	graphql	-	0
 <time>	-	swarm.sh merge	api repos/ashourixyz/swarm-dev/compare/:id	rest	-	0
+<time>	-	swarm.sh merge	api repos/ashourixyz/swarm-dev/commits/main	rest	-	0
+<time>	-	swarm.sh merge	api repos/ashourixyz/swarm-dev/commits/:id/check-runs	rest	paginate	0
+<time>	-	swarm.sh merge	api repos/ashourixyz/swarm-dev/commits/:id/status	rest	paginate	0
```

## merge_readers_code calls:fg

```diff
 gh api repos/ashourixyz/swarm-dev/compare/1111111111111111111111111111111111111111...main
+gh api --jq .sha repos/ashourixyz/swarm-dev/commits/main
+gh api --paginate repos/ashourixyz/swarm-dev/commits/7777777777777777777777777777777777777777/check-runs\?per_page=100
+gh api --paginate repos/ashourixyz/swarm-dev/commits/7777777777777777777777777777777777777777/status\?per_page=100
```

## merge_readers_unprotected files

```diff
 written <root>/fx/1111111111111111111111111111111111111111.status.n
+written <root>/fx/7777777777777777777777777777777777777777.checks.n
+written <root>/fx/7777777777777777777777777777777777777777.status.n
```

```diff
 written <root>/fx/branch.n
+written <root>/fx/commit.main.n
```

## merge_readers_unprotected file:<root>/fx/7777777777777777777777777777777777777777.checks.n

```diff
^
+1
```

## merge_readers_unprotected file:<root>/fx/7777777777777777777777777777777777777777.status.n

```diff
^
+1
```

## merge_readers_unprotected file:<root>/fx/commit.main.n

```diff
^
+1
```

## merge_readers_unprotected file:<root>/gh.log

```diff
 api repos/o/r/compare/1111111111111111111111111111111111111111...main
+api --jq .sha repos/o/r/commits/main
+api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs?per_page=100
+api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status?per_page=100
```

## merge_readers_unprotected file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	pr view	graphql	-	0
 <time>	-	swarm.sh merge	api repos/o/r/compare/:id	rest	-	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/main	rest	-	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/:id/check-runs	rest	paginate	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/:id/status	rest	paginate	0
```

## merge_readers_unprotected calls:fg

```diff
 gh api repos/o/r/compare/1111111111111111111111111111111111111111...main
+gh api --jq .sha repos/o/r/commits/main
+gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs\?per_page=100
+gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status\?per_page=100
```

## dropped_merge_own_story file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	pr view	graphql	-	0
 <time>	-	swarm.sh merge	api repos/o/r/compare/:id	rest	-	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/main	rest	-	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/:id/check-runs	rest	paginate	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/:id/status	rest	paginate	0
```

## dropped_merge_own_story calls:fg

```diff
 gh api repos/o/r/compare/ef3318880c33c1f48f7474ecd2479bed419ad0ec...main
+gh api --jq .sha repos/o/r/commits/main
+gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs\?per_page=100
+gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status\?per_page=100
```

## dropped_merge_head_carried file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	pr view	graphql	-	0
 <time>	-	swarm.sh merge	api repos/o/r/compare/:id	rest	-	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/main	rest	-	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/:id/check-runs	rest	paginate	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/:id/status	rest	paginate	0
```

## dropped_merge_head_carried calls:fg

```diff
 gh api repos/o/r/compare/f9ec6b876a6e3a7f217f4c1108073567bcf69e9f...main
+gh api --jq .sha repos/o/r/commits/main
+gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs\?per_page=100
+gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status\?per_page=100
```

## dropped_merge_head_clean file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	pr view	graphql	-	0
 <time>	-	swarm.sh merge	api repos/o/r/compare/:id	rest	-	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/main	rest	-	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/:id/check-runs	rest	paginate	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/:id/status	rest	paginate	0
```

## dropped_merge_head_clean calls:fg

```diff
 gh api repos/o/r/compare/1d360f8b43a3ba13d12912f0b63c87704708d90b...main
+gh api --jq .sha repos/o/r/commits/main
+gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs\?per_page=100
+gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status\?per_page=100
```

## dropped_merge_head_space_clean file:<root>/a b/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	pr view	graphql	-	0
 <time>	-	swarm.sh merge	api repos/o/r/compare/:id	rest	-	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/main	rest	-	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/:id/check-runs	rest	paginate	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/:id/status	rest	paginate	0
```

## dropped_merge_head_space_clean calls:fg

```diff
 gh api repos/o/r/compare/1d360f8b43a3ba13d12912f0b63c87704708d90b...main
+gh api --jq .sha repos/o/r/commits/main
+gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs\?per_page=100
+gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status\?per_page=100
```

## dropped_merge_list_moved file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	pr view	graphql	-	0
 <time>	-	swarm.sh merge	api repos/o/r/compare/:id	rest	-	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/main	rest	-	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/:id/check-runs	rest	paginate	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/:id/status	rest	paginate	0
```

## dropped_merge_list_moved calls:fg

```diff
 gh api repos/o/r/compare/372e272368b2a761155a1d46a189547780e19693...main
+gh api --jq .sha repos/o/r/commits/main
+gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs\?per_page=100
+gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status\?per_page=100
```

## dropped_merge_no_merge file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	pr view	graphql	-	0
 <time>	-	swarm.sh merge	api repos/o/r/compare/:id	rest	-	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/main	rest	-	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/:id/check-runs	rest	paginate	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/:id/status	rest	paginate	0
```

## dropped_merge_no_merge calls:fg

```diff
 gh api repos/o/r/compare/212b32e1c96c5c0d242ff53c6a6a40e255c94882...main
+gh api --jq .sha repos/o/r/commits/main
+gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs\?per_page=100
+gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status\?per_page=100
```

## merge_union_resolved files

```diff
 written <root>/agents.log
+written <root>/fx/7777777777777777777777777777777777777777.checks.n
+written <root>/fx/7777777777777777777777777777777777777777.status.n
```

```diff
 written <root>/fx/branch.n
+written <root>/fx/commit.main.n
```

## merge_union_resolved file:<root>/fx/7777777777777777777777777777777777777777.checks.n

```diff
^
+1
```

## merge_union_resolved file:<root>/fx/7777777777777777777777777777777777777777.status.n

```diff
^
+1
```

## merge_union_resolved file:<root>/fx/commit.main.n

```diff
^
+1
```

## merge_union_resolved file:<root>/gh.log

```diff
 api repos/o/r/compare/f001e7539c3b18530ede9104230d8ac7ac50bc1c...main
+api --jq .sha repos/o/r/commits/main
+api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs?per_page=100
+api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status?per_page=100
```

## merge_union_resolved file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	pr view	graphql	-	0
 <time>	-	swarm.sh merge	api repos/o/r/compare/:id	rest	-	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/main	rest	-	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/:id/check-runs	rest	paginate	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/:id/status	rest	paginate	0
 <time>	-	swarm.sh merge	pr merge	graphql	-	0
```

## merge_union_resolved calls:fg

```diff
 gh api repos/o/r/compare/f001e7539c3b18530ede9104230d8ac7ac50bc1c...main
+gh api --jq .sha repos/o/r/commits/main
+gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs\?per_page=100
+gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status\?per_page=100
```

## merge_flaky files

```diff
 written <root>/fx/1111111111111111111111111111111111111111.status.n
+written <root>/fx/7777777777777777777777777777777777777777.checks.n
+written <root>/fx/7777777777777777777777777777777777777777.status.n
```

```diff
 written <root>/fx/branch.n
+written <root>/fx/commit.main.n
```

## merge_flaky file:<root>/fx/7777777777777777777777777777777777777777.checks.n

```diff
^
+1
```

## merge_flaky file:<root>/fx/7777777777777777777777777777777777777777.status.n

```diff
^
+1
```

## merge_flaky file:<root>/fx/commit.main.n

```diff
^
+1
```

## merge_flaky file:<root>/gh.log

```diff
 api repos/o/r/compare/1111111111111111111111111111111111111111...main
+api --jq .sha repos/o/r/commits/main
+api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs?per_page=100
+api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status?per_page=100
```

## merge_flaky file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	pr view	graphql	-	0
 <time>	-	swarm.sh merge	api repos/o/r/compare/:id	rest	-	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/main	rest	-	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/:id/check-runs	rest	paginate	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/:id/status	rest	paginate	0
```

## merge_flaky calls:fg

```diff
 gh api repos/o/r/compare/1111111111111111111111111111111111111111...main
+gh api --jq .sha repos/o/r/commits/main
+gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs\?per_page=100
+gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status\?per_page=100
```

## merge_reconcile_fail files

```diff
 written <root>/fx/1111111111111111111111111111111111111111.status.n
+written <root>/fx/7777777777777777777777777777777777777777.checks.n
+written <root>/fx/7777777777777777777777777777777777777777.status.n
```

```diff
 written <root>/fx/branch.n
+written <root>/fx/commit.main.n
```

## merge_reconcile_fail file:<root>/fx/7777777777777777777777777777777777777777.checks.n

```diff
^
+1
```

## merge_reconcile_fail file:<root>/fx/7777777777777777777777777777777777777777.status.n

```diff
^
+1
```

## merge_reconcile_fail file:<root>/fx/commit.main.n

```diff
^
+1
```

## merge_reconcile_fail file:<root>/gh.log

```diff
 api repos/o/r/compare/1111111111111111111111111111111111111111...main
+api --jq .sha repos/o/r/commits/main
+api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs?per_page=100
+api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status?per_page=100
```

## merge_reconcile_fail file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	pr view	graphql	-	0
 <time>	-	swarm.sh merge	api repos/o/r/compare/:id	rest	-	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/main	rest	-	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/:id/check-runs	rest	paginate	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/:id/status	rest	paginate	0
```

## merge_reconcile_fail calls:fg

```diff
 gh api repos/o/r/compare/1111111111111111111111111111111111111111...main
+gh api --jq .sha repos/o/r/commits/main
+gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs\?per_page=100
+gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status\?per_page=100
```

## merge_queue_bad files

```diff
 written <root>/fx/1111111111111111111111111111111111111111.status.n
+written <root>/fx/7777777777777777777777777777777777777777.checks.n
+written <root>/fx/7777777777777777777777777777777777777777.status.n
+written <root>/fx/commit.main.n
```

## merge_queue_bad file:<root>/fx/7777777777777777777777777777777777777777.checks.n

```diff
^
+1
```

## merge_queue_bad file:<root>/fx/7777777777777777777777777777777777777777.status.n

```diff
^
+1
```

## merge_queue_bad file:<root>/fx/commit.main.n

```diff
^
+1
```

## merge_queue_bad file:<root>/gh.log

```diff
 pr view 7 --repo o/r --json state
+api --jq .sha repos/o/r/commits/main
+api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs?per_page=100
+api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status?per_page=100
```

## merge_queue_bad file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	pr view	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/main	rest	-	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/:id/check-runs	rest	paginate	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/:id/status	rest	paginate	0
```

## merge_queue_bad calls:fg

```diff
 gh pr view 7 --repo o/r --json state
+gh api --jq .sha repos/o/r/commits/main
+gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs\?per_page=100
+gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status\?per_page=100
```

## merge_grant_case files

```diff
 written <root>/fx/1111111111111111111111111111111111111111.status.n
+written <root>/fx/7777777777777777777777777777777777777777.checks.n
+written <root>/fx/7777777777777777777777777777777777777777.status.n
```

```diff
 written <root>/fx/branch.n
+written <root>/fx/commit.main.n
```

## merge_grant_case file:<root>/fx/7777777777777777777777777777777777777777.checks.n

```diff
^
+1
```

## merge_grant_case file:<root>/fx/7777777777777777777777777777777777777777.status.n

```diff
^
+1
```

## merge_grant_case file:<root>/fx/commit.main.n

```diff
^
+1
```

## merge_grant_case file:<root>/gh.log

```diff
 api repos/o/r/compare/1111111111111111111111111111111111111111...main
+api --jq .sha repos/o/r/commits/main
+api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs?per_page=100
+api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status?per_page=100
```

## merge_grant_case file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
 <time>	-	swarm.sh merge	api repos/o/r/compare/:id	rest	-	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/main	rest	-	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/:id/check-runs	rest	paginate	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/:id/status	rest	paginate	0
```

## merge_grant_case calls:fg

```diff
 gh api repos/o/r/compare/1111111111111111111111111111111111111111...main
+gh api --jq .sha repos/o/r/commits/main
+gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs\?per_page=100
+gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status\?per_page=100
```

## merge_red_base stdout

```diff
-merged: https://github.com/o/r/pull/7 (squash, head 1111111, merge commit aaaaaaa); waiting for CI on main
-main-ci: ok
-deleted: <root>/proj/docs/stories/s.md
```

## merge_red_base stderr

```diff
 swarm: merge: the GraphQL read of o/r failed (gh: Not Found (HTTP 404)), so polls read it by REST until one succeeds
+swarm: merge: main is red at 7777777: lint (failure); nothing but a fix-main story's PR merges into main until CI there is green; run swarm.sh merge again then
```

## merge_red_base exit

```diff
-0
+1
```

## merge_red_base files

```diff
-deleted <root>/proj/docs/stories/s.md
-written <root>/agents.log
```

```diff
-written <root>/fx/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa.checks.n
-written <root>/fx/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa.runs.n
-written <root>/fx/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa.status.n
+written <root>/fx/7777777777777777777777777777777777777777.checks.n
+written <root>/fx/7777777777777777777777777777777777777777.status.n
```

```diff
 written <root>/fx/branch.n
+written <root>/fx/commit.main.n
```

```diff
-written <root>/fx/mergecommit
```

```diff
-written <root>/fx/state
-written <root>/fx/wf.ci.yml.n
```

```diff
-written <root>/fx/workflows.n
```

## merge_red_base file:<root>/fx/7777777777777777777777777777777777777777.checks.n

```diff
^
+1
```

## merge_red_base file:<root>/fx/7777777777777777777777777777777777777777.status.n

```diff
^
+1
```

## merge_red_base file:<root>/fx/commit.main.n

```diff
^
+1
```

## merge_red_base file:<root>/fx/files.n

```diff
-2
+1
```

## merge_red_base file:<root>/gh.log

```diff
-pr merge 7 --repo o/r --squash --match-head-commit 1111111111111111111111111111111111111111
-pr view 7 --repo o/r --json state,mergeCommit
+api --jq .sha repos/o/r/commits/main
+api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs?per_page=100
+api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status?per_page=100
```

```diff
-api repos/o/r/contents/.github/workflows?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
-api -H Accept: application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
-api --paginate repos/o/r/pulls/7/files?per_page=100
-api --paginate repos/o/r/actions/runs?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa&per_page=100
-api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs?per_page=100
-api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status?per_page=100
-pr view https://github.com/o/r/pull/7 --json state
```

## merge_red_base file:<root>/proj/.swarm/events.tsv

```diff
-<time>	merge	s	-	ok ~~ version=<version>
-<time>	main-ci	s	-	ok ~~ version=<version>
-<time>	reconcile	s	-	ok (finished) ~~ version=<version>
+<time>	merge	s	-	main is red at 7777777: lint (failure); nothing but a fix-main story's PR merges into main until CI there is green; run swarm.sh merge again then ~~ version=<version>
```

## merge_red_base file:<root>/proj/.swarm/gh-calls.tsv

```diff
-<time>	-	swarm.sh merge	pr merge	graphql	-	0
-<time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/main	rest	-	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/:id/check-runs	rest	paginate	0
+<time>	-	swarm.sh merge	api repos/o/r/commits/:id/status	rest	paginate	0
```

```diff
-<time>	-	swarm.sh merge	api repos/o/r/contents/.github/workflows	rest	-	0
-<time>	-	swarm.sh merge	api repos/o/r/contents/.github/workflows/ci.yml	rest	-	0
-<time>	-	swarm.sh merge	api repos/o/r/pulls/:id/files	rest	paginate	0
-<time>	-	swarm.sh merge	api repos/o/r/actions/runs	rest	paginate	0
-<time>	-	swarm.sh merge	api repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs	rest	paginate	0
-<time>	-	swarm.sh merge	api repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status	rest	paginate	0
-<time>	-	swarm.sh merge	pr view	graphql	-	0
```

## merge_red_base calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,mergeCommit] gh pr view 7 --repo o/r --json state\,mergeCommit

```diff
-gh pr view 7 --repo o/r --json state\,mergeCommit
```

## merge_red_base calls:[bash <tree>/bin/gh-shim/gh pr view https://github.com/o/r/pull/7 --json state] gh pr view https://github.com/o/r/pull/7 --json state

```diff
-gh pr view https://github.com/o/r/pull/7 --json state
```

## merge_red_base calls:fg

```diff
-gh pr merge 7 --repo o/r --squash --match-head-commit 1111111111111111111111111111111111111111
+gh api --jq .sha repos/o/r/commits/main
+gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs\?per_page=100
+gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status\?per_page=100
```

```diff
-gh api repos/o/r/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
-gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
-gh api --paginate repos/o/r/pulls/7/files\?per_page=100
-gh api --paginate repos/o/r/actions/runs\?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\&per_page=100
-gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs\?per_page=100
-gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
-herdr agent list
```
