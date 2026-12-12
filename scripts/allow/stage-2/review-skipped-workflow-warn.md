---
story: review-skipped-workflow-warn
kind: fix
---

# merge names a workflow whose types skip synchronize

ci.yml in the dropped fixtures runs on `pull_request` types `[opened]` alone, so it is not waited on, and it has no run on the head.
merge now reads the head's workflow runs to find that out, and prints `not run on <sha7>: .github/workflows/ci.yml (its types skip synchronize)` once.
The wait and the merge are otherwise unchanged.

## dropped_merge_own_story stdout

```diff
^
+not run on ef33188: .github/workflows/ci.yml (its types skip synchronize)
```

## dropped_merge_own_story file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api repos/o/r/actions/workflows	rest	paginate	0
 <time>	-	swarm.sh merge	api repos/o/r/compare/:id	rest	-	0
+<time>	-	swarm.sh merge	api repos/o/r/actions/runs	rest	paginate	0
```

## dropped_merge_own_story calls:fg

```diff
 gh api --paginate repos/o/r/actions/workflows\?per_page=100
 gh api repos/o/r/compare/main...ef3318880c33c1f48f7474ecd2479bed419ad0ec
+gh api --paginate repos/o/r/actions/runs\?head_sha=ef3318880c33c1f48f7474ecd2479bed419ad0ec\&per_page=100
```

## dropped_merge_unchecked stdout

```diff
^
+not run on dfc3e11: .github/workflows/ci.yml (its types skip synchronize)
```

## dropped_merge_unchecked file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api repos/o/r/actions/workflows	rest	paginate	0
 <time>	-	swarm.sh merge	api repos/o/r/compare/:id	rest	-	0
+<time>	-	swarm.sh merge	api repos/o/r/actions/runs	rest	paginate	0
```

## dropped_merge_unchecked calls:fg

```diff
 gh api --paginate repos/o/r/actions/workflows\?per_page=100
 gh api repos/o/r/compare/main...dfc3e110a3c1be91cdc5225f471cd48332ae967e
+gh api --paginate repos/o/r/actions/runs\?head_sha=dfc3e110a3c1be91cdc5225f471cd48332ae967e\&per_page=100
```
