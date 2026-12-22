---
story: merge-rows-go
kind: fix
---

# status leaves out the PRs the swarm merges itself

merge_rows printed `awaiting your merge` for every PR of an item in review, so under `merge = agent`, or
under `merge = human` with an agreed HLD that grants `merge`, status and next's gate called a PR the
user's that the swarm merges. The Go that ports it (`_reader merge-rows`) prints such a PR no row, unless
a hold, dropped base lines, `costs: money` or a refused merge since its review makes it the user's.

So next's step names the review group's conductor (`conduct <epic>`) in place of the gate, status's
Waiting on you loses the row, and under a grant the lead's queue loses the `merge:` line, with the heads
pass's reads of that PR's head, checks and review threads that the line led to.

## next_report_in_review stdout

```diff
-gate
-only you can move the board now:
+conduct e
+s is in review in the active epic e, and waits on its review agent, which a conductor starts
```

```diff
-  awaiting your merge: s https://github.com/o/r/pull/7
```

## next_report_in_review_step stdout

```diff
-gate
-only you can move the board now:
-  awaiting your merge: s https://github.com/o/r/pull/7
+conduct e
+s is in review in the active epic e, and waits on its review agent, which a conductor starts
```

## next_report_in_review_step file:<root>/proj/.swarm/step-cache

```diff
-gate
-only you can move the board now:
-  awaiting your merge: s https://github.com/o/r/pull/7
+conduct e
+s is in review in the active epic e, and waits on its review agent, which a conductor starts
```

## next_report_status stdout

```diff
-  awaiting your merge: s https://github.com/o/r/pull/7
```

## lead_noagent_granted_before stdout

```diff
^
-merge: na-gb https://github.com/o/r/pull/7
```

```diff
-merge: na-gb https://github.com/o/r/pull/7
```

## lead_noagent_granted_before file:<root>/proj/.swarm/events.tsv

```diff
-<time>	lead-woken	na-gb	w:lead	ok (merge) ~~ version=<version>
```

## lead_noagent_granted_before file:<root>/proj/.swarm/gh-calls.tsv

```diff
-<time>	-	swarm.sh wait	pr view	graphql	-	0
-<time>	-	swarm.sh wait	api repos/o/r/commits/:id/check-runs	rest	paginate	0
-<time>	-	swarm.sh wait	api repos/o/r/commits/:id/status	rest	paginate	0
-<time>	-	swarm.sh wait	api repos/o/r/commits/refs/pull/:id/merge	rest	-	1
-<time>	-	swarm.sh wait	api repos/o/r/contents/.github/workflows	rest	-	1
-<time>	-	swarm.sh wait	api graphql	graphql	-	0
```

```diff
-<time>	-	swarm.sh wait	api graphql	graphql	-	0
```

## lead_noagent_granted_before file:<root>/proj/.swarm/lead/green

```diff
-https://github.com/o/r/pull/7 1111111111111111111111111111111111111111
```

## lead_noagent_granted_before file:<root>/proj/.swarm/lead/heads

```diff
-green merge: na-gb https://github.com/o/r/pull/7
```

## lead_noagent_granted_before file:<root>/proj/.swarm/lead/seen

```diff
-merge: na-gb https://github.com/o/r/pull/7
```

## lead_noagent_granted_before file:<root>/proj/.swarm/lead/threads

```diff
-https://github.com/o/r/pull/7 1111111111111111111111111111111111111111 none
```

## lead_noagent_granted_before calls:fg

```diff
-gh pr view 7 --repo o/r --json headRefOid\,state\,baseRefName\,changedFiles --jq \[.headRefOid\,\ .state\,\ .baseRefName\,\ \(.changedFiles\ \|\ tostring\)\]\ \|\ join\(\"\ \"\)
-gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
-gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
-gh api repos/o/r/commits/refs/pull/7/merge
-gh api repos/o/r/contents/.github/workflows\?ref=1111111111111111111111111111111111111111
-gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

```diff
-gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## lead_noagent_granted_after stdout

```diff
^
-merge: na-ga https://github.com/o/r/pull/7
```

```diff
-merge: na-ga https://github.com/o/r/pull/7
```

## lead_noagent_granted_after file:<root>/proj/.swarm/events.tsv

```diff
-<time>	lead-woken	na-ga	w:lead	ok (merge) ~~ version=<version>
```

## lead_noagent_granted_after file:<root>/proj/.swarm/gh-calls.tsv

```diff
-<time>	-	swarm.sh wait	pr view	graphql	-	0
-<time>	-	swarm.sh wait	api repos/o/r/commits/:id/check-runs	rest	paginate	0
-<time>	-	swarm.sh wait	api repos/o/r/commits/:id/status	rest	paginate	0
-<time>	-	swarm.sh wait	api repos/o/r/commits/refs/pull/:id/merge	rest	-	1
-<time>	-	swarm.sh wait	api repos/o/r/contents/.github/workflows	rest	-	1
-<time>	-	swarm.sh wait	api graphql	graphql	-	0
```

```diff
-<time>	-	swarm.sh wait	api graphql	graphql	-	0
```

## lead_noagent_granted_after file:<root>/proj/.swarm/lead/green

```diff
-https://github.com/o/r/pull/7 1111111111111111111111111111111111111111
```

## lead_noagent_granted_after file:<root>/proj/.swarm/lead/heads

```diff
-green merge: na-ga https://github.com/o/r/pull/7
```

## lead_noagent_granted_after file:<root>/proj/.swarm/lead/seen

```diff
-merge: na-ga https://github.com/o/r/pull/7
```

## lead_noagent_granted_after file:<root>/proj/.swarm/lead/threads

```diff
-https://github.com/o/r/pull/7 1111111111111111111111111111111111111111 none
```

## lead_noagent_granted_after calls:fg

```diff
-gh pr view 7 --repo o/r --json headRefOid\,state\,baseRefName\,changedFiles --jq \[.headRefOid\,\ .state\,\ .baseRefName\,\ \(.changedFiles\ \|\ tostring\)\]\ \|\ join\(\"\ \"\)
-gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
-gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
-gh api repos/o/r/commits/refs/pull/7/merge
-gh api repos/o/r/contents/.github/workflows\?ref=1111111111111111111111111111111111111111
-gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

```diff
-gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```
