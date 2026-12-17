---
story: wait-pr-switch
kind: stage
---

# wait-pr ends on an INT to its pid alone

The binary's wait-pr entry catches TERM, HUP and INT alike and ends at once, to its pid or to its group, with 128+N and no gh call after.
bash's wait-pr did so for TERM and HUP, and for an INT to its process group, but on an INT to its pid alone it waited out the pause, whose sleep the INT did not reach, read again, found the head green and exited 0.
The Go ends there with 130, as the watch entry does (watch-switch), so its second pass, its green lines and its first-green line are gone.

## wait_pr_int_pid stdout

```diff
-green:
-  test (success)
-exit 0
-gh calls after the signal: 3
+exit 130
+gh calls after the signal: 0
```

## wait_pr_int_pid files

```diff
-written <root>/proj/.swarm/events.tsv
```

## wait_pr_int_pid file:<root>/fx/1111111111111111111111111111111111111111.checks.n

```diff
-2
+1
```

## wait_pr_int_pid file:<root>/fx/1111111111111111111111111111111111111111.status.n

```diff
-2
+1
```

## wait_pr_int_pid file:<root>/fx/poll.n

```diff
-3
+2
```

## wait_pr_int_pid file:<root>/gh.log

```diff
 -- signal
-api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query($o: String!, $r: String!, $n: Int!, $h: GitObjectID!) { rateLimit { remaining limit resetAt } repository(owner: $o, name: $r) { pullRequest(number: $n) { headRefOid mergeable baseRefName state changedFiles headRefName } object(oid: $h) { ...C } } } fragment C on Commit { oid statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename ... on CheckRun { databaseId name status conclusion permalink } ... on StatusContext { context state targetUrl } } } } checkSuites(first: 100) { totalCount nodes { status conclusion workflowRun { databaseId event url file { path } } } } }
-api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs?per_page=100 -i
-api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status?per_page=100 -i
```

## wait_pr_int_pid file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh wait-pr	api repos/o/r/contents/.github/workflows	rest	-	0
-<time>	-	swarm.sh wait-pr	api graphql	graphql	-	1
-<time>	-	swarm.sh wait-pr	api repos/o/r/commits/:id/check-runs	rest	paginate	0
-<time>	-	swarm.sh wait-pr	api repos/o/r/commits/:id/status	rest	paginate	0
```

## wait_pr_int_pid calls:fg

```diff
 gh api repos/o/r/contents/.github/workflows\?ref=1111111111111111111111111111111111111111 -i
-gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
-gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100 -i
-gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100 -i
```
