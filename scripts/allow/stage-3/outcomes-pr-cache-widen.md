---
story: outcomes-pr-cache-widen
kind: stage
---

# outcomes keeps the PRs of every story whose PRs can no longer change

outcomes now keeps a story's PRs in .swarm/outcomes-prs.tsv when the story is off the board, with its text or without, or on the board with status blocked, and gh's answer has no PR open and no check pending, an empty answer included.
So each fixture that runs outcomes, flow or dataset over such a story writes more lines to the cache.
In outcomes_cache and outcomes_cache_open, the second run takes those stories from the cache and makes fewer `pr list --head` calls.
In outcomes_cache_bad, the cache cannot be written, so stderr says so for each newly kept story.
The dataset fixtures' hunks name beta's line as it is since #2122 gave beta a second PR, pull/7, and dataset_gh_down's cache hunk is gone, as neither tree writes the cache there now.
flow_review_wait, which #2136 added later, keeps gamma and the long-named story too, so it has a hunk here as well; the tag run from v0.47.2 found both (fixture-tag-run).

## dataset file:<root>/proj/.swarm/outcomes-prs.tsv

```diff
 beta	2026-11-04/2	https://github.com/o/r/pull/2 MERGED <time> <time> 0 <time>/<time>/SUCCESS <time> <time>,https://github.com/o/r/pull/7 MERGED <time> <time> 0   <time>
+gamma	2026-11-07/1	https://github.com/o/r/pull/3 MERGED <time> <time> 0 <time>/<time>/SUCCESS <time> <time>
+outcomes-story-with-a-name-past-	2026-11-16/1	
```

## dataset_cmd_body file:<root>/proj/.swarm/outcomes-prs.tsv

```diff
 beta	2026-11-04/2	https://github.com/o/r/pull/2 MERGED <time> <time> 0 <time>/<time>/SUCCESS <time> <time>,https://github.com/o/r/pull/7 MERGED <time> <time> 0   <time>
+gamma	2026-11-07/1	https://github.com/o/r/pull/3 MERGED <time> <time> 0 <time>/<time>/SUCCESS <time> <time>
+outcomes-story-with-a-name-past-	2026-11-16/1	
```

## dataset_empty_text file:<root>/proj/.swarm/outcomes-prs.tsv

```diff
 beta	2026-11-04/2	https://github.com/o/r/pull/2 MERGED <time> <time> 0 <time>/<time>/SUCCESS <time> <time>,https://github.com/o/r/pull/7 MERGED <time> <time> 0   <time>
+delta	2026-11-16/1	https://github.com/o/r/pull/4 MERGED <time> <time> 0 <time>/<time>/FAILURE <time> <time>
+outcomes-story-with-a-name-past-	2026-11-16/1	
```

## dataset_kept file:<root>/proj/.swarm/outcomes-prs.tsv

```diff
 beta	2026-11-04/2	https://github.com/o/r/pull/2 MERGED <time> <time> 0 <time>/<time>/SUCCESS <time> <time>,https://github.com/o/r/pull/7 MERGED <time> <time> 0   <time>
+gamma	2026-11-07/1	https://github.com/o/r/pull/3 MERGED <time> <time> 0 <time>/<time>/SUCCESS <time> <time>
+outcomes-story-with-a-name-past-	2026-11-16/1	
```

## dataset_skips file:<root>/proj/.swarm/outcomes-prs.tsv

```diff
 beta	2026-11-04/2	https://github.com/o/r/pull/2 MERGED <time> <time> 0 <time>/<time>/SUCCESS <time> <time>,https://github.com/o/r/pull/7 MERGED <time> <time> 0   <time>
+outcomes-story-with-a-name-past-	2026-11-16/1	
```

## flow_body file:<root>/proj/.swarm/outcomes-prs.tsv

```diff
 alpha	2026-11-02/1	https://github.com/o/r/pull/1 MERGED <time> <time> 1 <time>/<time>/SUCCESS;<time>//SUCCESS <time>;<time> <time>
+gamma	2026-11-07/1	https://github.com/o/r/pull/3 MERGED <time> <time> 0 <time>/<time>/SUCCESS <time> <time>
+outcomes-story-with-a-name-past-	2026-11-16/1	
```

## flow_ci_health file:<root>/proj/.swarm/outcomes-prs.tsv

```diff
 alpha	2026-11-02/1	https://github.com/o/r/pull/1 MERGED <time> <time> 1 <time>/<time>/SUCCESS;<time>//SUCCESS <time>;<time> <time>
+gamma	2026-11-07/1	https://github.com/o/r/pull/3 MERGED <time> <time> 0 <time>/<time>/SUCCESS <time> <time>
+outcomes-story-with-a-name-past-	2026-11-16/1	
```

## flow_cost file:<root>/proj/.swarm/outcomes-prs.tsv

```diff
 alpha	2026-11-02/1	https://github.com/o/r/pull/1 MERGED <time> <time> 1 <time>/<time>/SUCCESS;<time>//SUCCESS <time>;<time> <time>
+epsilon	2026-11-20/1	
+eta	2026-10-31/1	
+gamma	2026-11-07/1	https://github.com/o/r/pull/3 MERGED <time> <time> 0 <time>/<time>/SUCCESS <time> <time>
+outcomes-story-with-a-name-past-	2026-11-16/1	
+zeta	2026-11-17/2	
```

## flow_epic_totals file:<root>/proj/.swarm/outcomes-prs.tsv

```diff
 alpha	2026-11-02/1	https://github.com/o/r/pull/1 MERGED <time> <time> 1 <time>/<time>/SUCCESS;<time>//SUCCESS <time>;<time> <time>
+gamma	2026-11-07/1	https://github.com/o/r/pull/3 MERGED <time> <time> 0 <time>/<time>/SUCCESS <time> <time>
+outcomes-story-with-a-name-past-	2026-11-16/1	
```

## flow_holds file:<root>/proj/.swarm/outcomes-prs.tsv

```diff
 alpha	2026-11-02/1	https://github.com/o/r/pull/1 MERGED <time> <time> 1 <time>/<time>/SUCCESS;<time>//SUCCESS <time>;<time> <time>
+gamma	2026-11-07/1	https://github.com/o/r/pull/3 MERGED <time> <time> 0 <time>/<time>/SUCCESS <time> <time>
+outcomes-story-with-a-name-past-	2026-11-16/1	
```

## flow_idle_slots file:<root>/proj/.swarm/outcomes-prs.tsv

```diff
 alpha	2026-11-02/1	https://github.com/o/r/pull/1 MERGED <time> <time> 1 <time>/<time>/SUCCESS;<time>//SUCCESS <time>;<time> <time>
+gamma	2026-11-07/1	https://github.com/o/r/pull/3 MERGED <time> <time> 0 <time>/<time>/SUCCESS <time> <time>
+outcomes-story-with-a-name-past-	2026-11-16/1	
```

## flow_incidents file:<root>/proj/.swarm/outcomes-prs.tsv

```diff
 alpha	2026-11-02/1	https://github.com/o/r/pull/1 MERGED <time> <time> 1 <time>/<time>/SUCCESS;<time>//SUCCESS <time>;<time> <time>
+gamma	2026-11-07/1	https://github.com/o/r/pull/3 MERGED <time> <time> 0 <time>/<time>/SUCCESS <time> <time>
+outcomes-story-with-a-name-past-	2026-11-16/1	
```

## flow_lead file:<root>/proj/.swarm/outcomes-prs.tsv

```diff
 alpha	2026-11-02/1	https://github.com/o/r/pull/1 MERGED <time> <time> 1 <time>/<time>/SUCCESS;<time>//SUCCESS <time>;<time> <time>
+gamma	2026-11-07/1	https://github.com/o/r/pull/3 MERGED <time> <time> 0 <time>/<time>/SUCCESS <time> <time>
+outcomes-story-with-a-name-past-	2026-11-16/1	
```

## flow_lead_not_json file:<root>/proj/.swarm/outcomes-prs.tsv

```diff
 alpha	2026-11-02/1	https://github.com/o/r/pull/1 MERGED <time> <time> 1 <time>/<time>/SUCCESS;<time>//SUCCESS <time>;<time> <time>
+gamma	2026-11-07/1	https://github.com/o/r/pull/3 MERGED <time> <time> 0 <time>/<time>/SUCCESS <time> <time>
+outcomes-story-with-a-name-past-	2026-11-16/1	
```

## flow_merge_ins file:<root>/proj/.swarm/outcomes-prs.tsv

```diff
 alpha	2026-11-02/1	https://github.com/o/r/pull/1 MERGED <time> <time> 1 <time>/<time>/SUCCESS;<time>//SUCCESS <time>;<time> <time>
+gamma	2026-11-07/1	https://github.com/o/r/pull/3 MERGED <time> <time> 1 <time>/<time>/SUCCESS <time> <time>
+outcomes-story-with-a-name-past-	2026-11-16/1	
```

## flow_model_fit file:<root>/proj/.swarm/outcomes-prs.tsv

```diff
 alpha	2026-11-02/1	https://github.com/o/r/pull/1 MERGED <time> <time> 1 <time>/<time>/SUCCESS;<time>//SUCCESS <time>;<time> <time>
+gamma	2026-11-07/1	https://github.com/o/r/pull/3 MERGED <time> <time> 0 <time>/<time>/SUCCESS <time> <time>
+outcomes-story-with-a-name-past-	2026-11-16/1	
```

## flow_no_cache file:<root>/proj/.swarm/outcomes-prs.tsv

```diff
 alpha	2026-11-02/1	https://github.com/o/r/pull/1 MERGED <time> <time> 1 <time>/<time>/SUCCESS;<time>//SUCCESS <time>;<time> <time>
+gamma	2026-11-07/1	https://github.com/o/r/pull/3 MERGED <time> <time> 0 <time>/<time>/SUCCESS <time> <time>
+outcomes-story-with-a-name-past-	2026-11-16/1	
```

## flow_review_loops file:<root>/proj/.swarm/outcomes-prs.tsv

```diff
 alpha	2026-11-02/1	https://github.com/o/r/pull/1 MERGED <time> <time> 1 <time>/<time>/SUCCESS;<time>//SUCCESS <time>;<time> <time>
+gamma	2026-11-07/1	https://github.com/o/r/pull/3 MERGED <time> <time> 0 <time>/<time>/SUCCESS <time> <time>
+outcomes-story-with-a-name-past-	2026-11-16/1	
```

## flow_reviewers file:<root>/proj/.swarm/outcomes-prs.tsv

```diff
 alpha	2026-11-02/1	https://github.com/o/r/pull/1 MERGED <time> <time> 1 <time>/<time>/SUCCESS;<time>//SUCCESS <time>;<time> <time>
+gamma	2026-11-07/1	https://github.com/o/r/pull/3 MERGED <time> <time> 0 <time>/<time>/SUCCESS <time> <time>
+outcomes-story-with-a-name-past-	2026-11-16/1	
```

## flow_rows_scene file:<root>/proj/.swarm/outcomes-prs.tsv

```diff
 alpha	2026-11-02/1	https://github.com/o/r/pull/1 MERGED <time> <time> 1 <time>/<time>/SUCCESS;<time>//SUCCESS <time>;<time> <time>
+gamma	2026-11-07/1	https://github.com/o/r/pull/3 MERGED <time> <time> 0 <time>/<time>/SUCCESS <time> <time>
+outcomes-story-with-a-name-past-	2026-11-16/1	
```

## flow_throughput file:<root>/proj/.swarm/outcomes-prs.tsv

```diff
 alpha	2026-11-02/1	https://github.com/o/r/pull/1 MERGED <time> <time> 1 <time>/<time>/SUCCESS;<time>//SUCCESS <time>;<time> <time>
+gamma	2026-11-07/1	https://github.com/o/r/pull/3 MERGED <time> <time> 0 <time>/<time>/SUCCESS <time> <time>
+outcomes-story-with-a-name-past-	2026-11-16/1	
```

## flow_time_in_state file:<root>/proj/.swarm/outcomes-prs.tsv

```diff
 alpha	2026-11-02/1	https://github.com/o/r/pull/1 MERGED <time> <time> 1 <time>/<time>/SUCCESS;<time>//SUCCESS <time>;<time> <time>
+gamma	2026-11-07/1	https://github.com/o/r/pull/3 MERGED <time> <time> 0 <time>/<time>/SUCCESS <time> <time>
+outcomes-story-with-a-name-past-	2026-11-16/1	
```

## outcomes file:<root>/proj/.swarm/outcomes-prs.tsv

```diff
 alpha	2026-11-02/1	https://github.com/o/r/pull/1 MERGED <time> <time> 1 <time>/<time>/SUCCESS;<time>//SUCCESS <time>;<time> <time>
+gamma	2026-11-07/1	https://github.com/o/r/pull/3 MERGED <time> <time> 0 <time>/<time>/SUCCESS <time> <time>
+outcomes-story-with-a-name-past-	2026-11-16/1	
```

## outcomes_body file:<root>/proj/.swarm/outcomes-prs.tsv

```diff
 alpha	2026-11-02/1	https://github.com/o/r/pull/1 MERGED <time> <time> 1 <time>/<time>/SUCCESS;<time>//SUCCESS <time>;<time> <time>
+gamma	2026-11-07/1	https://github.com/o/r/pull/3 MERGED <time> <time> 0 <time>/<time>/SUCCESS <time> <time>
+outcomes-story-with-a-name-past-	2026-11-16/1	
```

## outcomes_cache file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh outcomes	pr list	graphql	-	0
 <time>	-	swarm.sh outcomes	pr list	graphql	-	0
 <time>	-	swarm.sh outcomes	pr list	graphql	-	0
 <time>	-	swarm.sh outcomes	pr list	graphql	-	0
 <time>	-	swarm.sh outcomes	pr list	graphql	-	0
 <time>	-	swarm.sh outcomes	pr list	graphql	-	0
 <time>	-	swarm.sh outcomes	pr list	graphql	-	0
 <time>	-	swarm.sh outcomes	pr list	graphql	-	0
 <time>	-	swarm.sh outcomes	pr list	graphql	-	0
 <time>	-	swarm.sh outcomes	pr list	graphql	-	0
 <time>	-	swarm.sh outcomes	pr list	graphql	-	0
 <time>	-	swarm.sh outcomes	pr list	graphql	-	0
 <time>	-	swarm.sh outcomes	pr list	graphql	-	0
-<time>	-	swarm.sh outcomes	pr list	graphql	-	0
-<time>	-	swarm.sh outcomes	pr list	graphql	-	0
```

## outcomes_cache file:<root>/proj/.swarm/outcomes-prs.tsv

```diff
 beta	2026-11-04/2	https://github.com/o/r/pull/2 MERGED <time> <time> 0 <time>/<time>/SUCCESS <time> <time>
+outcomes-story-with-a-name-past-	2026-11-16/1	
```

## outcomes_cache calls:fg

```diff
 gh pr list --head story/delta --state all --json url\,state\,mergedAt\,createdAt\,baseRefName\,commits\,statusCheckRollup\,closedAt --jq $'def base_merge($b): .messageHeadline | startswith("Merge ") and ((ltrimstr("Merge ")\n          | ltrimstr("remote-tracking ") | ltrimstr("branch ") | split(" ")[0] | ltrimstr("\\u0027") | rtrimstr("\\u0027")\n          | ltrimstr("origin/")) == $b);\n        .[] | .baseRefName as $b | [.url, .state, .mergedAt // "", .createdAt, ([.commits[] | select(base_merge($b))] | length),\n          ([.statusCheckRollup[]? | (.startedAt // "") + "/" + (.completedAt // "") + "/" + (.conclusion // .state // "")] | join(";")),\n          ([.commits[] | select(base_merge($b) | not) | .committedDate] | join(";")), .closedAt // "",\n          ([.statusCheckRollup[]? | select((.status != null and .status != "COMPLETED") or .state == "PENDING" or .state == "EXPECTED")] | length)] | @tsv'
-gh pr list --head story/outcomes-story-with-a-name-past- --state all --json url\,state\,mergedAt\,createdAt\,baseRefName\,commits\,statusCheckRollup\,closedAt --jq $'def base_merge($b): .messageHeadline | startswith("Merge ") and ((ltrimstr("Merge ")\n          | ltrimstr("remote-tracking ") | ltrimstr("branch ") | split(" ")[0] | ltrimstr("\\u0027") | rtrimstr("\\u0027")\n          | ltrimstr("origin/")) == $b);\n        .[] | .baseRefName as $b | [.url, .state, .mergedAt // "", .createdAt, ([.commits[] | select(base_merge($b))] | length),\n          ([.statusCheckRollup[]? | (.startedAt // "") + "/" + (.completedAt // "") + "/" + (.conclusion // .state // "")] | join(";")),\n          ([.commits[] | select(base_merge($b) | not) | .committedDate] | join(";")), .closedAt // "",\n          ([.statusCheckRollup[]? | select((.status != null and .status != "COMPLETED") or .state == "PENDING" or .state == "EXPECTED")] | length)] | @tsv'
```

```diff
 gh pr list -R o/r --state merged --limit 1000 --json url\,mergedAt\,title\,body\,files --search merged:2026-11-05..2026-11-25
 gh pr list --head story/delta --state all --json url\,state\,mergedAt\,createdAt\,baseRefName\,commits\,statusCheckRollup\,closedAt --jq $'def base_merge($b): .messageHeadline | startswith("Merge ") and ((ltrimstr("Merge ")\n          | ltrimstr("remote-tracking ") | ltrimstr("branch ") | split(" ")[0] | ltrimstr("\\u0027") | rtrimstr("\\u0027")\n          | ltrimstr("origin/")) == $b);\n        .[] | .baseRefName as $b | [.url, .state, .mergedAt // "", .createdAt, ([.commits[] | select(base_merge($b))] | length),\n          ([.statusCheckRollup[]? | (.startedAt // "") + "/" + (.completedAt // "") + "/" + (.conclusion // .state // "")] | join(";")),\n          ([.commits[] | select(base_merge($b) | not) | .committedDate] | join(";")), .closedAt // "",\n          ([.statusCheckRollup[]? | select((.status != null and .status != "COMPLETED") or .state == "PENDING" or .state == "EXPECTED")] | length)] | @tsv'
 gh pr list --head story/gamma --state all --json url\,state\,mergedAt\,createdAt\,baseRefName\,commits\,statusCheckRollup\,closedAt --jq $'def base_merge($b): .messageHeadline | startswith("Merge ") and ((ltrimstr("Merge ")\n          | ltrimstr("remote-tracking ") | ltrimstr("branch ") | split(" ")[0] | ltrimstr("\\u0027") | rtrimstr("\\u0027")\n          | ltrimstr("origin/")) == $b);\n        .[] | .baseRefName as $b | [.url, .state, .mergedAt // "", .createdAt, ([.commits[] | select(base_merge($b))] | length),\n          ([.statusCheckRollup[]? | (.startedAt // "") + "/" + (.completedAt // "") + "/" + (.conclusion // .state // "")] | join(";")),\n          ([.commits[] | select(base_merge($b) | not) | .committedDate] | join(";")), .closedAt // "",\n          ([.statusCheckRollup[]? | select((.status != null and .status != "COMPLETED") or .state == "PENDING" or .state == "EXPECTED")] | length)] | @tsv'
-gh pr list --head story/outcomes-story-with-a-name-past- --state all --json url\,state\,mergedAt\,createdAt\,baseRefName\,commits\,statusCheckRollup\,closedAt --jq $'def base_merge($b): .messageHeadline | startswith("Merge ") and ((ltrimstr("Merge ")\n          | ltrimstr("remote-tracking ") | ltrimstr("branch ") | split(" ")[0] | ltrimstr("\\u0027") | rtrimstr("\\u0027")\n          | ltrimstr("origin/")) == $b);\n        .[] | .baseRefName as $b | [.url, .state, .mergedAt // "", .createdAt, ([.commits[] | select(base_merge($b))] | length),\n          ([.statusCheckRollup[]? | (.startedAt // "") + "/" + (.completedAt // "") + "/" + (.conclusion // .state // "")] | join(";")),\n          ([.commits[] | select(base_merge($b) | not) | .committedDate] | join(";")), .closedAt // "",\n          ([.statusCheckRollup[]? | select((.status != null and .status != "COMPLETED") or .state == "PENDING" or .state == "EXPECTED")] | length)] | @tsv'
```

## outcomes_cache_bad stderr

```diff
^
 swarm: outcomes: cannot write <root>/proj/.swarm/outcomes-prs.tsv; alpha's PRs are read from gh again next run
+swarm: outcomes: cannot write <root>/proj/.swarm/outcomes-prs.tsv; gamma's PRs are read from gh again next run
+swarm: outcomes: cannot write <root>/proj/.swarm/outcomes-prs.tsv; outcomes-story-with-a-name-past-'s PRs are read from gh again next run
```

```diff
 swarm: outcomes: cannot write <root>/proj/.swarm/outcomes-prs.tsv; outcomes-story-with-a-name-past-'s PRs are read from gh again next run
 swarm: outcomes: cannot write <root>/proj/.swarm/outcomes-prs.tsv; alpha's PRs are read from gh again next run
+swarm: outcomes: cannot write <root>/proj/.swarm/outcomes-prs.tsv; gamma's PRs are read from gh again next run
+swarm: outcomes: cannot write <root>/proj/.swarm/outcomes-prs.tsv; outcomes-story-with-a-name-past-'s PRs are read from gh again next run
```

## outcomes_cache_open file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh outcomes	pr list	graphql	-	0
 <time>	-	swarm.sh outcomes	pr list	graphql	-	0
 <time>	-	swarm.sh outcomes	pr list	graphql	-	0
 <time>	-	swarm.sh outcomes	pr list	graphql	-	0
 <time>	-	swarm.sh outcomes	pr list	graphql	-	0
 <time>	-	swarm.sh outcomes	pr list	graphql	-	0
 <time>	-	swarm.sh outcomes	pr list	graphql	-	0
 <time>	-	swarm.sh outcomes	pr list	graphql	-	0
 <time>	-	swarm.sh outcomes	pr list	graphql	-	0
 <time>	-	swarm.sh outcomes	pr list	graphql	-	0
 <time>	-	swarm.sh outcomes	pr list	graphql	-	0
 <time>	-	swarm.sh outcomes	pr list	graphql	-	0
-<time>	-	swarm.sh outcomes	pr list	graphql	-	0
```

## outcomes_cache_open file:<root>/proj/.swarm/outcomes-prs.tsv

```diff
 alpha	2026-11-02/1	https://github.com/o/r/pull/1 MERGED <time> <time> 1 <time>/<time>/SUCCESS;<time>//SUCCESS <time>;<time> <time>
+outcomes-story-with-a-name-past-	2026-11-16/1	
```

## outcomes_cache_open calls:fg

```diff
 gh pr list -R o/r --state merged --limit 1000 --json url\,mergedAt\,title\,body\,files --search merged:2026-11-02..2026-11-25
 gh pr list --head story/beta --state all --json url\,state\,mergedAt\,createdAt\,baseRefName\,commits\,statusCheckRollup\,closedAt --jq $'def base_merge($b): .messageHeadline | startswith("Merge ") and ((ltrimstr("Merge ")\n          | ltrimstr("remote-tracking ") | ltrimstr("branch ") | split(" ")[0] | ltrimstr("\\u0027") | rtrimstr("\\u0027")\n          | ltrimstr("origin/")) == $b);\n        .[] | .baseRefName as $b | [.url, .state, .mergedAt // "", .createdAt, ([.commits[] | select(base_merge($b))] | length),\n          ([.statusCheckRollup[]? | (.startedAt // "") + "/" + (.completedAt // "") + "/" + (.conclusion // .state // "")] | join(";")),\n          ([.commits[] | select(base_merge($b) | not) | .committedDate] | join(";")), .closedAt // "",\n          ([.statusCheckRollup[]? | select((.status != null and .status != "COMPLETED") or .state == "PENDING" or .state == "EXPECTED")] | length)] | @tsv'
 gh pr list --head story/delta --state all --json url\,state\,mergedAt\,createdAt\,baseRefName\,commits\,statusCheckRollup\,closedAt --jq $'def base_merge($b): .messageHeadline | startswith("Merge ") and ((ltrimstr("Merge ")\n          | ltrimstr("remote-tracking ") | ltrimstr("branch ") | split(" ")[0] | ltrimstr("\\u0027") | rtrimstr("\\u0027")\n          | ltrimstr("origin/")) == $b);\n        .[] | .baseRefName as $b | [.url, .state, .mergedAt // "", .createdAt, ([.commits[] | select(base_merge($b))] | length),\n          ([.statusCheckRollup[]? | (.startedAt // "") + "/" + (.completedAt // "") + "/" + (.conclusion // .state // "")] | join(";")),\n          ([.commits[] | select(base_merge($b) | not) | .committedDate] | join(";")), .closedAt // "",\n          ([.statusCheckRollup[]? | select((.status != null and .status != "COMPLETED") or .state == "PENDING" or .state == "EXPECTED")] | length)] | @tsv'
 gh pr list --head story/gamma --state all --json url\,state\,mergedAt\,createdAt\,baseRefName\,commits\,statusCheckRollup\,closedAt --jq $'def base_merge($b): .messageHeadline | startswith("Merge ") and ((ltrimstr("Merge ")\n          | ltrimstr("remote-tracking ") | ltrimstr("branch ") | split(" ")[0] | ltrimstr("\\u0027") | rtrimstr("\\u0027")\n          | ltrimstr("origin/")) == $b);\n        .[] | .baseRefName as $b | [.url, .state, .mergedAt // "", .createdAt, ([.commits[] | select(base_merge($b))] | length),\n          ([.statusCheckRollup[]? | (.startedAt // "") + "/" + (.completedAt // "") + "/" + (.conclusion // .state // "")] | join(";")),\n          ([.commits[] | select(base_merge($b) | not) | .committedDate] | join(";")), .closedAt // "",\n          ([.statusCheckRollup[]? | select((.status != null and .status != "COMPLETED") or .state == "PENDING" or .state == "EXPECTED")] | length)] | @tsv'
-gh pr list --head story/outcomes-story-with-a-name-past- --state all --json url\,state\,mergedAt\,createdAt\,baseRefName\,commits\,statusCheckRollup\,closedAt --jq $'def base_merge($b): .messageHeadline | startswith("Merge ") and ((ltrimstr("Merge ")\n          | ltrimstr("remote-tracking ") | ltrimstr("branch ") | split(" ")[0] | ltrimstr("\\u0027") | rtrimstr("\\u0027")\n          | ltrimstr("origin/")) == $b);\n        .[] | .baseRefName as $b | [.url, .state, .mergedAt // "", .createdAt, ([.commits[] | select(base_merge($b))] | length),\n          ([.statusCheckRollup[]? | (.startedAt // "") + "/" + (.completedAt // "") + "/" + (.conclusion // .state // "")] | join(";")),\n          ([.commits[] | select(base_merge($b) | not) | .committedDate] | join(";")), .closedAt // "",\n          ([.statusCheckRollup[]? | select((.status != null and .status != "COMPLETED") or .state == "PENDING" or .state == "EXPECTED")] | length)] | @tsv'
```

## outcomes_empty_text file:<root>/proj/.swarm/outcomes-prs.tsv

```diff
 alpha	2026-11-02/1	https://github.com/o/r/pull/1 MERGED <time> <time> 1 <time>/<time>/SUCCESS;<time>//SUCCESS <time>;<time> <time>
+delta	2026-11-16/1	https://github.com/o/r/pull/4 MERGED <time> <time> 0 <time>/<time>/FAILURE <time> <time>
+outcomes-story-with-a-name-past-	2026-11-16/1	
+outcomes-story-with-a-name-past-thirty-two	2026-11-11/1	https://github.com/o/r/pull/5 MERGED <time> <time> 0  <time> <time>
```

## outcomes_flow file:<root>/proj/.swarm/outcomes-prs.tsv

```diff
 alpha	2026-11-02/1	https://github.com/o/r/pull/1 MERGED <time> <time> 1 <time>/<time>/SUCCESS;<time>//SUCCESS <time>;<time> <time>
+gamma	2026-11-07/1	https://github.com/o/r/pull/3 MERGED <time> <time> 0 <time>/<time>/SUCCESS <time> <time>
+outcomes-story-with-a-name-past-	2026-11-16/1	
```

## outcomes_kinds file:<root>/proj/.swarm/outcomes-prs.tsv

```diff
 alpha	2026-11-02/1	https://github.com/o/r/pull/1 MERGED <time> <time> 1 <time>/<time>/SUCCESS;<time>//SUCCESS <time>;<time> <time>
+gamma	2026-11-07/1	https://github.com/o/r/pull/3 MERGED <time> <time> 0 <time>/<time>/SUCCESS <time> <time>
+ghost	2026-11-18/1	
+outcomes-story-with-a-name-past-	2026-11-16/1	
```

## outcomes_since files

```diff
 written <root>/proj/.swarm/gh-calls.tsv
+written <root>/proj/.swarm/outcomes-prs.tsv
```

## outcomes_since file:<root>/proj/.swarm/outcomes-prs.tsv

```diff
^
+outcomes-story-with-a-name-past-	2026-11-16/1	
```

## flow_review_wait file:<root>/proj/.swarm/outcomes-prs.tsv

```diff
 alpha	2026-11-02/1	https://github.com/o/r/pull/1 MERGED <time> <time> 1 <time>/<time>/SUCCESS;<time>//SUCCESS <time>;<time> <time>
+gamma	2026-11-07/1	https://github.com/o/r/pull/3 MERGED <time> <time> 0 <time>/<time>/SUCCESS <time> <time>
+outcomes-story-with-a-name-past-	2026-11-16/1	
```
