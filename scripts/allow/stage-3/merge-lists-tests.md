---
story: merge-lists-tests
kind: stage
---

# swarm.sh merge checks a port story's touches before it merges

Before a story PR in this plugin's own repo merges, merge asks whether the PR changes a `tests/` file that its `port: true` story's touches do not list on the base.
merge_readers_code merges a PR in that repo from a project whose origin is another path.
So merge asks GitHub whether the repo was renamed, cannot read the touches, prints one warning and merges as before.

## merge_readers_code stderr

```diff
 swarm: merge: the GraphQL read of ashourixyz/swarm-dev failed (gh: Not Found (HTTP 404)), so polls read it by REST until one succeeds
+warning: merge: cannot tell whether the story's touches list each tests/ file https://github.com/ashourixyz/swarm-dev/pull/7 changes (<root>/proj's origin is <root>/origin.git (root/origin), not ashourixyz/swarm-dev); merge --release checks it again
```

## merge_readers_code calls:fg

```diff
 gh api repos/ashourixyz/swarm-dev/compare/main...1111111111111111111111111111111111111111
+gh api repos/ashourixyz/swarm-dev --jq .full_name
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
```

## merge_readers_code file:<root>/gh.log

```diff
 api repos/ashourixyz/swarm-dev/compare/main...1111111111111111111111111111111111111111
+api repos/ashourixyz/swarm-dev --jq .full_name
 pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state,isDraft,headRefOid
```

## merge_readers_code file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	repo view	graphql	-	0
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	api repos/ashourixyz/swarm-dev/compare/:id	rest	-	0
+<time>	-	swarm.sh merge	api repos/ashourixyz/swarm-dev	rest	-	1
```
