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
