---
story: review-thread-merge-line
kind: fix
---

# a green merge: line reads its PR's review threads again just before it prints

The heads pass read the PR's threads, and the queue printed the merge: line off that pass's verdict, up to SWARM_LEAD_HEADS_EVERY old (#2140).
Now _review-lines reads the threads of each green merge: line that the seen file lacks, just before it prints.
So each fixture whose wait --lead prints a new green merge: line gains one GraphQL threads read for each of that line's PRs.

## lead_noagent_granted_after calls:fg

```diff
 gh api --jq .sha repos/o/r/commits/main
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
 herdr agent list
```

## lead_noagent_granted_after file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh wait	api repos/o/r/commits/main	rest	-	0
 <time>	-	swarm.sh wait	api repos/o/r/commits/:id/check-runs	rest	paginate	0
 <time>	-	swarm.sh wait	api repos/o/r/commits/:id/status	rest	paginate	0
+<time>	-	swarm.sh wait	api graphql	graphql	-	0
```

## lead_noagent_granted_before calls:fg

```diff
 gh api --jq .sha repos/o/r/commits/main
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
 herdr agent list
```

## lead_noagent_granted_before file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh wait	api repos/o/r/commits/main	rest	-	0
 <time>	-	swarm.sh wait	api repos/o/r/commits/:id/check-runs	rest	paginate	0
 <time>	-	swarm.sh wait	api repos/o/r/commits/:id/status	rest	paginate	0
+<time>	-	swarm.sh wait	api graphql	graphql	-	0
```

## lead_noagent_held_money calls:fg

```diff
 gh api --jq .sha repos/o/r/commits/main
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## lead_noagent_held_money file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh wait	api repos/o/r/commits/main	rest	-	0
 <time>	-	swarm.sh wait	api repos/o/r/commits/:id/check-runs	rest	paginate	0
 <time>	-	swarm.sh wait	api repos/o/r/commits/:id/status	rest	paginate	0
+<time>	-	swarm.sh wait	api graphql	graphql	-	0
```

## lead_prs_cached calls:fg

```diff
 gh api --jq .sha repos/o/r/commits/main
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## lead_prs_cached file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh wait	api repos/o/r/commits/main	rest	-	0
 <time>	-	swarm.sh wait	api repos/o/r/commits/:id/check-runs	rest	paginate	0
 <time>	-	swarm.sh wait	api repos/o/r/commits/:id/status	rest	paginate	0
+<time>	-	swarm.sh wait	api graphql	graphql	-	0
```

## lead_prs_gate_fails calls:fg

```diff
 gh api --jq .sha repos/o/r/commits/main
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
 herdr agent list
 gh pr view 7 --repo o/r --json headRefOid\,state\,baseRefName\,changedFiles --jq \[.headRefOid\,\ .state\,\ .baseRefName\,\ \(.changedFiles\ \|\ tostring\)\]\ \|\ join\(\"\ \"\)
 gh api --paginate repos/o/r/commits/2222222222222222222222222222222222222222/check-runs\?per_page=100
```

## lead_prs_gate_fails file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh wait	api repos/o/r/commits/main	rest	-	0
 <time>	-	swarm.sh wait	api repos/o/r/commits/:id/check-runs	rest	paginate	0
 <time>	-	swarm.sh wait	api repos/o/r/commits/:id/status	rest	paginate	0
+<time>	-	swarm.sh wait	api graphql	graphql	-	0
 <time>	-	swarm.sh wait	pr view	graphql	-	0
 <time>	-	swarm.sh wait	api repos/o/r/commits/:id/check-runs	rest	paginate	1
 <time>	-	swarm.sh wait	repo view	graphql	-	0
```

## lead_prs_held_dropped calls:fg

```diff
 gh api --jq .sha repos/o/r/commits/main
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=8
```

## lead_prs_held_dropped file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh wait	api repos/o/r/commits/main	rest	-	0
 <time>	-	swarm.sh wait	api repos/o/r/commits/:id/check-runs	rest	paginate	0
 <time>	-	swarm.sh wait	api repos/o/r/commits/:id/status	rest	paginate	0
+<time>	-	swarm.sh wait	api graphql	graphql	-	0
+<time>	-	swarm.sh wait	api graphql	graphql	-	0
```

## lead_prs_held_paths calls:fg

```diff
 gh api --jq .sha repos/o/r/commits/main
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=8
```

## lead_prs_held_paths file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh wait	api repos/o/r/commits/main	rest	-	0
 <time>	-	swarm.sh wait	api repos/o/r/commits/:id/check-runs	rest	paginate	0
 <time>	-	swarm.sh wait	api repos/o/r/commits/:id/status	rest	paginate	0
+<time>	-	swarm.sh wait	api graphql	graphql	-	0
+<time>	-	swarm.sh wait	api graphql	graphql	-	0
```

## lead_prs_held_unreadable calls:fg

```diff
 gh api --jq .sha repos/o/r/commits/main
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## lead_prs_held_unreadable file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh wait	api repos/o/r/commits/main	rest	-	0
 <time>	-	swarm.sh wait	api repos/o/r/commits/:id/check-runs	rest	paginate	0
 <time>	-	swarm.sh wait	api repos/o/r/commits/:id/status	rest	paginate	0
+<time>	-	swarm.sh wait	api graphql	graphql	-	0
```

## lead_prs_merge calls:fg

```diff
 gh api --jq .sha repos/o/r/commits/main
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## lead_prs_merge file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh wait	api repos/o/r/commits/main	rest	-	0
 <time>	-	swarm.sh wait	api repos/o/r/commits/:id/check-runs	rest	paginate	0
 <time>	-	swarm.sh wait	api repos/o/r/commits/:id/status	rest	paginate	0
+<time>	-	swarm.sh wait	api graphql	graphql	-	0
```

## lead_prs_merged calls:fg

```diff
 gh api --jq .sha repos/o/r/commits/main
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=8
```

## lead_prs_merged file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh wait	api repos/o/r/commits/main	rest	-	0
 <time>	-	swarm.sh wait	api repos/o/r/commits/:id/check-runs	rest	paginate	0
 <time>	-	swarm.sh wait	api repos/o/r/commits/:id/status	rest	paginate	0
+<time>	-	swarm.sh wait	api graphql	graphql	-	0
+<time>	-	swarm.sh wait	api graphql	graphql	-	0
```

## lead_prs_money calls:fg

```diff
 gh api --jq .sha repos/o/r/commits/main
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## lead_prs_money file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh wait	api repos/o/r/commits/main	rest	-	0
 <time>	-	swarm.sh wait	api repos/o/r/commits/:id/check-runs	rest	paginate	0
 <time>	-	swarm.sh wait	api repos/o/r/commits/:id/status	rest	paginate	0
+<time>	-	swarm.sh wait	api graphql	graphql	-	0
```

## lead_prs_poll calls:fg

```diff
 gh api --jq .sha repos/o/r/commits/main
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## lead_prs_poll file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh wait	api repos/o/r/commits/main	rest	-	0
 <time>	-	swarm.sh wait	api repos/o/r/commits/:id/check-runs	rest	paginate	0
 <time>	-	swarm.sh wait	api repos/o/r/commits/:id/status	rest	paginate	0
+<time>	-	swarm.sh wait	api graphql	graphql	-	0
```

## lead_prs_view_fails calls:fg

```diff
 gh api --jq .sha repos/o/r/commits/main
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
 herdr agent list
 gh pr view 7 --repo o/r --json headRefOid\,state\,baseRefName\,changedFiles --jq \[.headRefOid\,\ .state\,\ .baseRefName\,\ \(.changedFiles\ \|\ tostring\)\]\ \|\ join\(\"\ \"\)
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
```

## lead_prs_view_fails file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh wait	api repos/o/r/commits/main	rest	-	0
 <time>	-	swarm.sh wait	api repos/o/r/commits/:id/check-runs	rest	paginate	0
 <time>	-	swarm.sh wait	api repos/o/r/commits/:id/status	rest	paginate	0
+<time>	-	swarm.sh wait	api graphql	graphql	-	0
 <time>	-	swarm.sh wait	pr view	graphql	-	1
 <time>	-	swarm.sh wait	repo view	graphql	-	0
 <time>	-	swarm.sh wait	pr list	graphql	-	0
```

## lead_queue_unsent_builder calls:fg

```diff
 gh api --jq .sha repos/o/r/commits/main
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
 herdr agent read w:b3 --source recent-unwrapped
 herdr agent read w:b1 --source recent-unwrapped
 herdr agent read w:b2 --source recent-unwrapped
```

## lead_queue_unsent_builder file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh wait	api repos/o/r/commits/main	rest	-	0
 <time>	-	swarm.sh wait	api repos/o/r/commits/:id/check-runs	rest	paginate	0
 <time>	-	swarm.sh wait	api repos/o/r/commits/:id/status	rest	paginate	0
+<time>	-	swarm.sh wait	api graphql	graphql	-	0
```

## lead_queue_unsent_review calls:fg

```diff
 gh api --jq .sha repos/o/r/commits/main
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=8
 herdr agent read w:r --source recent-unwrapped
```

## lead_queue_unsent_review file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh wait	api repos/o/r/commits/main	rest	-	0
 <time>	-	swarm.sh wait	api repos/o/r/commits/:id/check-runs	rest	paginate	0
 <time>	-	swarm.sh wait	api repos/o/r/commits/:id/status	rest	paginate	0
+<time>	-	swarm.sh wait	api graphql	graphql	-	0
+<time>	-	swarm.sh wait	api graphql	graphql	-	0
```

## review_unread calls:fg

```diff
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
 gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
 gh api graphql -f o=o -f r=r -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequests\(states:\ OPEN\,\ first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ number\ url\ headRefName\ isCrossRepository\ isInMergeQueue\ timelineItems\(last:\ 1\,\ itemTypes:\ \[ADDED_TO_MERGE_QUEUE_EVENT\,\ REMOVED_FROM_MERGE_QUEUE_EVENT\]\)\ \{\ nodes\ \{\ __typename\ ...\ on\ RemovedFromMergeQueueEvent\ \{\ createdAt\ reason\ \}\ \}\ \}\ \}\ \}\ \}\ \}
 gh api --jq .default_branch repos/o/r
 gh api --jq .sha repos/o/r/commits/main
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## review_unread file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh wait	api graphql	graphql	-	0
 <time>	-	swarm.sh wait	repo view	graphql	-	0
 <time>	-	swarm.sh wait	pr list	graphql	-	0
 <time>	-	swarm.sh wait	api graphql	graphql	-	1
 <time>	-	swarm.sh wait	api repos/o/r	rest	-	0
 <time>	-	swarm.sh wait	api repos/o/r/commits/main	rest	-	0
 <time>	-	swarm.sh wait	api repos/o/r/commits/:id/check-runs	rest	paginate	0
 <time>	-	swarm.sh wait	api repos/o/r/commits/:id/status	rest	paginate	0
+<time>	-	swarm.sh wait	api graphql	graphql	-	0
```
