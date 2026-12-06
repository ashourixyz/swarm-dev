---
story: gh-graphql-polls
pr: 1331
kind: fix
---

# wait-pr tries a GraphQL poll first and falls back to the REST reads

Each wait-pr pass now tries one GraphQL query for the PR's head fields and its head's checks before the REST reads.
The fixtures' gh stub answers no such query: it serves its merge-queue reply, `queue`, which it has no file for, so the call fails with a 404 and counts `queue.n`.
wait-pr then takes the same REST reads as before and says once on stderr that it reads by REST.
So stdout and exit are the same in both trees.
The differences are that stderr line, the GraphQL call before each pass's REST reads in the call logs, and the stub's `queue.n` counter.

## ci_gate_wait_pr_green stderr

```diff
^
+swarm: wait-pr: the GraphQL read of o/r failed (gh: Not Found (HTTP 404)), so polls read it by REST until one succeeds
```

## ci_gate_wait_pr_green files

```diff
 written <root>/fx/1111111111111111111111111111111111111111.status.n
+written <root>/fx/queue.n
```

## ci_gate_wait_pr_green file:<root>/fx/queue.n

```diff
^
+2
```

## ci_gate_wait_pr_green file:<root>/gh.log

```diff
^
+api graphql -f o=o -f r=r -F n=7 -f query=query($o: String!, $r: String!, $n: Int!) { rateLimit { remaining limit resetAt } repository(owner: $o, name: $r) { pullRequest(number: $n) { headRefOid mergeable baseRefName state changedFiles headRefName commits(last: 1) { nodes { commit { ...C } } } } } } fragment C on Commit { oid statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename ... on CheckRun { databaseId name status conclusion permalink } ... on StatusContext { context state targetUrl } } } } checkSuites(first: 100) { totalCount nodes { status conclusion workflowRun { databaseId event url file { path } } } } }
```

```diff
 pr view 7 --repo o/r --json headRefOid,mergeable,baseRefName,state,changedFiles,headRefName
+api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query($o: String!, $r: String!, $n: Int!, $h: GitObjectID!) { rateLimit { remaining limit resetAt } repository(owner: $o, name: $r) { pullRequest(number: $n) { headRefOid mergeable baseRefName state changedFiles headRefName } object(oid: $h) { ...C } } } fragment C on Commit { oid statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename ... on CheckRun { databaseId name status conclusion permalink } ... on StatusContext { context state targetUrl } } } } checkSuites(first: 100) { totalCount nodes { status conclusion workflowRun { databaseId event url file { path } } } } }
```

## ci_gate_wait_pr_green file:<root>/proj/.swarm/gh-calls.tsv

```diff
^
+<time>	-	swarm.sh wait-pr	api graphql	graphql	-	1
```

```diff
 <time>	-	swarm.sh wait-pr	pr view	graphql	-	0
+<time>	-	swarm.sh wait-pr	api graphql	graphql	-	1
```

## ci_gate_wait_pr_green calls:fg

```diff
^
+gh api graphql -f o=o -f r=r -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
```

```diff
 gh pr view 7 --repo o/r --json headRefOid\,mergeable\,baseRefName\,state\,changedFiles\,headRefName -q \[.headRefOid\,\ .mergeable\,\ .baseRefName\,\ .state\,\ \(.changedFiles\ \|\ tostring\)\,\ .headRefName\]\ \|\ join\(\"\ \"\)
+gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
```

## ci_gate_wait_pr_pending stderr

```diff
^
+swarm: wait-pr: the GraphQL read of o/r failed (gh: Not Found (HTTP 404)), so polls read it by REST until one succeeds
```

## ci_gate_wait_pr_pending files

```diff
 written <root>/fx/1111111111111111111111111111111111111111.status.n
+written <root>/fx/queue.n
```

## ci_gate_wait_pr_pending file:<root>/fx/queue.n

```diff
^
+3
```

## ci_gate_wait_pr_pending file:<root>/gh.log

```diff
^
+api graphql -f o=o -f r=r -F n=7 -f query=query($o: String!, $r: String!, $n: Int!) { rateLimit { remaining limit resetAt } repository(owner: $o, name: $r) { pullRequest(number: $n) { headRefOid mergeable baseRefName state changedFiles headRefName commits(last: 1) { nodes { commit { ...C } } } } } } fragment C on Commit { oid statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename ... on CheckRun { databaseId name status conclusion permalink } ... on StatusContext { context state targetUrl } } } } checkSuites(first: 100) { totalCount nodes { status conclusion workflowRun { databaseId event url file { path } } } } }
```

```diff
 pr view 7 --repo o/r --json headRefOid,mergeable,baseRefName,state,changedFiles,headRefName
+api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query($o: String!, $r: String!, $n: Int!, $h: GitObjectID!) { rateLimit { remaining limit resetAt } repository(owner: $o, name: $r) { pullRequest(number: $n) { headRefOid mergeable baseRefName state changedFiles headRefName } object(oid: $h) { ...C } } } fragment C on Commit { oid statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename ... on CheckRun { databaseId name status conclusion permalink } ... on StatusContext { context state targetUrl } } } } checkSuites(first: 100) { totalCount nodes { status conclusion workflowRun { databaseId event url file { path } } } } }
```

```diff
 api repos/o/r/contents/.github/workflows?ref=1111111111111111111111111111111111111111 -i
+api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query($o: String!, $r: String!, $n: Int!, $h: GitObjectID!) { rateLimit { remaining limit resetAt } repository(owner: $o, name: $r) { pullRequest(number: $n) { headRefOid mergeable baseRefName state changedFiles headRefName } object(oid: $h) { ...C } } } fragment C on Commit { oid statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename ... on CheckRun { databaseId name status conclusion permalink } ... on StatusContext { context state targetUrl } } } } checkSuites(first: 100) { totalCount nodes { status conclusion workflowRun { databaseId event url file { path } } } } }
```

## ci_gate_wait_pr_pending file:<root>/proj/.swarm/gh-calls.tsv

```diff
^
+<time>	-	swarm.sh wait-pr	api graphql	graphql	-	1
```

```diff
 <time>	-	swarm.sh wait-pr	pr view	graphql	-	0
+<time>	-	swarm.sh wait-pr	api graphql	graphql	-	1
```

```diff
 <time>	-	swarm.sh wait-pr	api repos/o/r/contents/.github/workflows	rest	-	0
+<time>	-	swarm.sh wait-pr	api graphql	graphql	-	1
```

## ci_gate_wait_pr_pending calls:fg

```diff
^
+gh api graphql -f o=o -f r=r -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
```

```diff
 gh pr view 7 --repo o/r --json headRefOid\,mergeable\,baseRefName\,state\,changedFiles\,headRefName -q \[.headRefOid\,\ .mergeable\,\ .baseRefName\,\ .state\,\ \(.changedFiles\ \|\ tostring\)\,\ .headRefName\]\ \|\ join\(\"\ \"\)
+gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
```

```diff
 gh api repos/o/r/contents/.github/workflows\?ref=1111111111111111111111111111111111111111 -i
+gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
```
