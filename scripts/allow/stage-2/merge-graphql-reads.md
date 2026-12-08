---
story: merge-graphql-reads
pr: 1376
kind: stage
---

# merge tries a GraphQL read of its head's checks first and falls back to REST

merge now reads its head's check runs, statuses and workflow runs in one GraphQL query (ci_gate poll) before the REST reads.
The fixtures' gh stubs answer no such query: merge_fixture.sh's serves `poll`, which no fixture writes, so the call fails with a 404 and counts `poll.n`.
The dropped-lines fixtures' stubs answer it without a `rateLimit`, so the read is unreadable.
merge then takes the same REST reads as before and says once on stderr that it reads by REST.
Its wait on a head it made by merging the base in (merge_elsewhere) polls the same way, and base_ci prints that wait's own fallback line on stdout.
So the decisions and exits are the same in both trees.
The differences are those lines, the GraphQL calls in the call logs, and the stub's `poll.n` counter.
merge's own GraphQL call is a background step of its own, `[bash <tree>/bin/gh-shim/gh api graphql ...]`: ci_gate poll, then a python3, starts the gh shim, and only a bash parent counts as waiting on it.
That placement is Linux's, read from /proc; a run on macOS puts the call on calls:fg, where this entry does not cover it.

## dropped_merge_own_story stderr

```diff
^
+swarm: merge: the GraphQL read of o/r failed (unreadable GraphQL answer: KeyError('rateLimit')), so polls read it by REST until one succeeds
```

## dropped_merge_own_story file:<root>/proj/.swarm/gh-calls.tsv

```diff
^
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## dropped_merge_unchecked stderr

```diff
^
+swarm: merge: the GraphQL read of o/r failed (unreadable GraphQL answer: KeyError('rateLimit')), so polls read it by REST until one succeeds
```

## dropped_merge_unchecked file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## go_paths_agentenv stderr

```diff
^
+swarm: merge: the GraphQL read of ashourixyz/swarm-dev failed (gh: Not Found (HTTP 404)), so polls read it by REST until one succeeds
```

## go_paths_agentenv files

```diff
 written <root>/fx/files.n
+written <root>/fx/poll.n
```

## go_paths_agentenv file:<root>/fx/poll.n

```diff
^
+1
```

## go_paths_agentenv file:<root>/gh.log

```diff
 pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName
+api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query($o: String!, $r: String!, $n: Int!, $h: GitObjectID!) { rateLimit { remaining limit resetAt } repository(owner: $o, name: $r) { pullRequest(number: $n) { headRefOid mergeable baseRefName state changedFiles headRefName } object(oid: $h) { ...C } } } fragment C on Commit { oid statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename ... on CheckRun { databaseId name status conclusion permalink } ... on StatusContext { context state targetUrl } } } } checkSuites(first: 100) { totalCount nodes { status conclusion workflowRun { databaseId event url file { path } } } } }
```

## go_paths_agentenv file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	1
```

## go_paths_guard stderr

```diff
^
+swarm: merge: the GraphQL read of ashourixyz/swarm-dev failed (gh: Not Found (HTTP 404)), so polls read it by REST until one succeeds
```

## go_paths_guard files

```diff
 written <root>/fx/files.n
+written <root>/fx/poll.n
```

## go_paths_guard file:<root>/fx/poll.n

```diff
^
+1
```

## go_paths_guard file:<root>/gh.log

```diff
 pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName
+api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query($o: String!, $r: String!, $n: Int!, $h: GitObjectID!) { rateLimit { remaining limit resetAt } repository(owner: $o, name: $r) { pullRequest(number: $n) { headRefOid mergeable baseRefName state changedFiles headRefName } object(oid: $h) { ...C } } } fragment C on Commit { oid statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename ... on CheckRun { databaseId name status conclusion permalink } ... on StatusContext { context state targetUrl } } } } checkSuites(first: 100) { totalCount nodes { status conclusion workflowRun { databaseId event url file { path } } } } }
```

## go_paths_guard file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	1
```

## go_paths_merge stderr

```diff
^
+swarm: merge: the GraphQL read of ashourixyz/swarm-dev failed (gh: Not Found (HTTP 404)), so polls read it by REST until one succeeds
```

## go_paths_merge files

```diff
 written <root>/fx/files.n
+written <root>/fx/poll.n
```

## go_paths_merge file:<root>/fx/poll.n

```diff
^
+1
```

## go_paths_merge file:<root>/gh.log

```diff
 pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName
+api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query($o: String!, $r: String!, $n: Int!, $h: GitObjectID!) { rateLimit { remaining limit resetAt } repository(owner: $o, name: $r) { pullRequest(number: $n) { headRefOid mergeable baseRefName state changedFiles headRefName } object(oid: $h) { ...C } } } fragment C on Commit { oid statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename ... on CheckRun { databaseId name status conclusion permalink } ... on StatusContext { context state targetUrl } } } } checkSuites(first: 100) { totalCount nodes { status conclusion workflowRun { databaseId event url file { path } } } } }
```

## go_paths_merge file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	1
```

## go_paths_plugin stderr

```diff
^
+swarm: merge: the GraphQL read of ashourixyz/swarm-dev failed (gh: Not Found (HTTP 404)), so polls read it by REST until one succeeds
```

## go_paths_plugin files

```diff
 written <root>/fx/files.n
+written <root>/fx/poll.n
```

## go_paths_plugin file:<root>/fx/poll.n

```diff
^
+1
```

## go_paths_plugin file:<root>/gh.log

```diff
 pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName
+api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query($o: String!, $r: String!, $n: Int!, $h: GitObjectID!) { rateLimit { remaining limit resetAt } repository(owner: $o, name: $r) { pullRequest(number: $n) { headRefOid mergeable baseRefName state changedFiles headRefName } object(oid: $h) { ...C } } } fragment C on Commit { oid statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename ... on CheckRun { databaseId name status conclusion permalink } ... on StatusContext { context state targetUrl } } } } checkSuites(first: 100) { totalCount nodes { status conclusion workflowRun { databaseId event url file { path } } } } }
```

## go_paths_plugin file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	1
```

## go_paths_release stderr

```diff
^
+swarm: merge: the GraphQL read of ashourixyz/swarm-dev failed (gh: Not Found (HTTP 404)), so polls read it by REST until one succeeds
```

## go_paths_release files

```diff
 written <root>/fx/files.n
+written <root>/fx/poll.n
```

## go_paths_release file:<root>/fx/poll.n

```diff
^
+1
```

## go_paths_release file:<root>/gh.log

```diff
 pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName
+api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query($o: String!, $r: String!, $n: Int!, $h: GitObjectID!) { rateLimit { remaining limit resetAt } repository(owner: $o, name: $r) { pullRequest(number: $n) { headRefOid mergeable baseRefName state changedFiles headRefName } object(oid: $h) { ...C } } } fragment C on Commit { oid statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename ... on CheckRun { databaseId name status conclusion permalink } ... on StatusContext { context state targetUrl } } } } checkSuites(first: 100) { totalCount nodes { status conclusion workflowRun { databaseId event url file { path } } } } }
```

## go_paths_release file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	1
```

## merge_board stderr

```diff
^
+swarm: merge: the GraphQL read of o/r failed (gh: Not Found (HTTP 404)), so polls read it by REST until one succeeds
```

## merge_board files

```diff
 written <root>/fx/mq.n
+written <root>/fx/poll.n
```

## merge_board file:<root>/fx/poll.n

```diff
^
+1
```

## merge_board file:<root>/gh.log

```diff
 repo view <root>/origin.git --json nameWithOwner
 api --paginate repos/o/r/pulls/7/files?per_page=100
+api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query($o: String!, $r: String!, $n: Int!, $h: GitObjectID!) { rateLimit { remaining limit resetAt } repository(owner: $o, name: $r) { pullRequest(number: $n) { headRefOid mergeable baseRefName state changedFiles headRefName } object(oid: $h) { ...C } } } fragment C on Commit { oid statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename ... on CheckRun { databaseId name status conclusion permalink } ... on StatusContext { context state targetUrl } } } } checkSuites(first: 100) { totalCount nodes { status conclusion workflowRun { databaseId event url file { path } } } } }
```

## merge_board file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	repo view	graphql	-	0
 <time>	-	swarm.sh merge	api repos/o/r/pulls/:id/files	rest	paginate	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	1
```

## merge_direct stderr

```diff
^
+swarm: merge: the GraphQL read of o/r failed (gh: Not Found (HTTP 404)), so polls read it by REST until one succeeds
```

## merge_direct files

```diff
 written <root>/fx/mq.n
+written <root>/fx/poll.n
```

## merge_direct file:<root>/fx/poll.n

```diff
^
+1
```

## merge_direct file:<root>/gh.log

```diff
 pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName
+api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query($o: String!, $r: String!, $n: Int!, $h: GitObjectID!) { rateLimit { remaining limit resetAt } repository(owner: $o, name: $r) { pullRequest(number: $n) { headRefOid mergeable baseRefName state changedFiles headRefName } object(oid: $h) { ...C } } } fragment C on Commit { oid statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename ... on CheckRun { databaseId name status conclusion permalink } ... on StatusContext { context state targetUrl } } } } checkSuites(first: 100) { totalCount nodes { status conclusion workflowRun { databaseId event url file { path } } } } }
```

## merge_direct file:<root>/proj/.swarm/gh-calls.tsv

```diff
^
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	1
```

## merge_elsewhere stdout

```diff
 base merged: https://github.com/o/r/pull/7 is now 3333333 (1111111 with main merged in); waiting up to 60s for its CI
+swarm: wait-pr: the GraphQL read of o/r failed (gh: Not Found (HTTP 404)), so polls read it by REST until one succeeds
```

## merge_elsewhere stderr

```diff
^
+swarm: merge: the GraphQL read of o/r failed (gh: Not Found (HTTP 404)), so polls read it by REST until one succeeds
```

## merge_elsewhere files

```diff
 written <root>/fx/pending-left
+written <root>/fx/poll.n
```

## merge_elsewhere file:<root>/fx/poll.n

```diff
^
+3
```

## merge_elsewhere file:<root>/gh.log

```diff
 pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName
+api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query($o: String!, $r: String!, $n: Int!, $h: GitObjectID!) { rateLimit { remaining limit resetAt } repository(owner: $o, name: $r) { pullRequest(number: $n) { headRefOid mergeable baseRefName state changedFiles headRefName } object(oid: $h) { ...C } } } fragment C on Commit { oid statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename ... on CheckRun { databaseId name status conclusion permalink } ... on StatusContext { context state targetUrl } } } } checkSuites(first: 100) { totalCount nodes { status conclusion workflowRun { databaseId event url file { path } } } } }
```

```diff
 api repos/o/r/compare/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb...1111111111111111111111111111111111111111
+api graphql -f o=o -f r=r -F n=7 -f query=query($o: String!, $r: String!, $n: Int!) { rateLimit { remaining limit resetAt } repository(owner: $o, name: $r) { pullRequest(number: $n) { headRefOid mergeable baseRefName state changedFiles headRefName commits(last: 1) { nodes { commit { ...C } } } } } } fragment C on Commit { oid statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename ... on CheckRun { databaseId name status conclusion permalink } ... on StatusContext { context state targetUrl } } } } checkSuites(first: 100) { totalCount nodes { status conclusion workflowRun { databaseId event url file { path } } } } }
```

```diff
 pr view 7 --repo o/r --json headRefOid,mergeable,baseRefName,state,changedFiles,headRefName -q [.headRefOid, .mergeable, .baseRefName, .state, (.changedFiles | tostring), .headRefName] | join(" ")
+api graphql -f o=o -f r=r -F n=7 -f h=3333333333333333333333333333333333333333 -f query=query($o: String!, $r: String!, $n: Int!, $h: GitObjectID!) { rateLimit { remaining limit resetAt } repository(owner: $o, name: $r) { pullRequest(number: $n) { headRefOid mergeable baseRefName state changedFiles headRefName } object(oid: $h) { ...C } } } fragment C on Commit { oid statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename ... on CheckRun { databaseId name status conclusion permalink } ... on StatusContext { context state targetUrl } } } } checkSuites(first: 100) { totalCount nodes { status conclusion workflowRun { databaseId event url file { path } } } } }
```

## merge_elsewhere file:<root>/proj/.swarm/gh-calls.tsv

```diff
^
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	1
```

```diff
 <time>	-	swarm.sh merge	api repos/o/r/compare/:id	rest	-	0
 <time>	-	swarm.sh merge	api repos/o/r/compare/:id	rest	-	0
 <time>	-	swarm.sh merge	api repos/o/r/compare/:id	rest	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	1
```

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	1
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	1
```

## merge_elsewhere calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api graphql -f o=o -f r=r -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}

```diff
^
+gh api graphql -f o=o -f r=r -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
+gh pr view 7 --repo o/r --json headRefOid\,mergeable\,baseRefName\,state\,changedFiles\,headRefName -q \[.headRefOid\,\ .mergeable\,\ .baseRefName\,\ .state\,\ \(.changedFiles\ \|\ tostring\)\,\ .headRefName\]\ \|\ join\(\"\ \"\)
+gh api graphql -f o=o -f r=r -F n=7 -f h=3333333333333333333333333333333333333333 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
+gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/check-runs\?per_page=100 -i
+gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100 -i
+gh api repos/o/r/commits/refs/pull/7/merge -i
+gh api repos/o/r/contents/.github/workflows\?ref=3333333333333333333333333333333333333333 -i
+gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml\?ref=3333333333333333333333333333333333333333 -i
+gh api --paginate repos/o/r/actions/workflows\?per_page=100 -i
+gh api repos/o/r/compare/main...3333333333333333333333333333333333333333 -i
```

## merge_elsewhere calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json headRefOid\,mergeable\,baseRefName\,state\,changedFiles\,headRefName -q \[.headRefOid\,\ .mergeable\,\ .baseRefName\,\ .state\,\ \(.changedFiles\ \|\ tostring\)\,\ .headRefName\]\ \|\ join\(\"\ \"\)

```diff
-gh pr view 7 --repo o/r --json headRefOid\,mergeable\,baseRefName\,state\,changedFiles\,headRefName -q \[.headRefOid\,\ .mergeable\,\ .baseRefName\,\ .state\,\ \(.changedFiles\ \|\ tostring\)\,\ .headRefName\]\ \|\ join\(\"\ \"\)
-gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/check-runs\?per_page=100 -i
-gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100 -i
-gh api repos/o/r/commits/refs/pull/7/merge -i
-gh api repos/o/r/contents/.github/workflows\?ref=3333333333333333333333333333333333333333 -i
-gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml\?ref=3333333333333333333333333333333333333333 -i
-gh api --paginate repos/o/r/actions/workflows\?per_page=100 -i
-gh api repos/o/r/compare/main...3333333333333333333333333333333333333333 -i
```

## merge_queue stderr

```diff
^
+swarm: merge: the GraphQL read of o/r failed (gh: Not Found (HTTP 404)), so polls read it by REST until one succeeds
```

## merge_queue files

```diff
 written <root>/fx/mq.n
+written <root>/fx/poll.n
```

## merge_queue file:<root>/fx/poll.n

```diff
^
+1
```

## merge_queue file:<root>/gh.log

```diff
 pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName
+api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query($o: String!, $r: String!, $n: Int!, $h: GitObjectID!) { rateLimit { remaining limit resetAt } repository(owner: $o, name: $r) { pullRequest(number: $n) { headRefOid mergeable baseRefName state changedFiles headRefName } object(oid: $h) { ...C } } } fragment C on Commit { oid statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename ... on CheckRun { databaseId name status conclusion permalink } ... on StatusContext { context state targetUrl } } } } checkSuites(first: 100) { totalCount nodes { status conclusion workflowRun { databaseId event url file { path } } } } }
```

## merge_queue file:<root>/proj/.swarm/gh-calls.tsv

```diff
^
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	1
```

## merge_red_main stderr

```diff
^
+swarm: merge: the GraphQL read of o/r failed (gh: Not Found (HTTP 404)), so polls read it by REST until one succeeds
```

## merge_red_main files

```diff
 written <root>/fx/mq.n
+written <root>/fx/poll.n
```

## merge_red_main file:<root>/fx/poll.n

```diff
^
+1
```

## merge_red_main file:<root>/gh.log

```diff
 pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName
+api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query($o: String!, $r: String!, $n: Int!, $h: GitObjectID!) { rateLimit { remaining limit resetAt } repository(owner: $o, name: $r) { pullRequest(number: $n) { headRefOid mergeable baseRefName state changedFiles headRefName } object(oid: $h) { ...C } } } fragment C on Commit { oid statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename ... on CheckRun { databaseId name status conclusion permalink } ... on StatusContext { context state targetUrl } } } } checkSuites(first: 100) { totalCount nodes { status conclusion workflowRun { databaseId event url file { path } } } } }
```

## merge_red_main file:<root>/proj/.swarm/gh-calls.tsv

```diff
^
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	1
```

## dropped_merge_own_story calls:[bash <tree>/bin/gh-shim/gh api graphql -f o=o -f r=r -F n=7 -f h=ef3318880c33c1f48f7474ecd2479bed419ad0ec -f query=query($o: String!, $r: String!, $n: Int!, $h: GitObjectID!) { rateLimit { remaining limit resetAt } repository(owner: $o, name: $r) { pullRequest(number: $n) { headRefOid mergeable baseRefName state changedFiles headRefName } object(oid: $h) { ...C } } } fragment C on Commit { oid statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename ... on CheckRun { databaseId name status conclusion permalink } ... on StatusContext { context state targetUrl } } } } checkSuites(first: 100) { totalCount nodes { status conclusion workflowRun { databaseId event url file { path } } } } }] gh api graphql -f o=o -f r=r -F n=7 -f h=ef3318880c33c1f48f7474ecd2479bed419ad0ec -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}

```diff
^
+gh api graphql -f o=o -f r=r -F n=7 -f h=ef3318880c33c1f48f7474ecd2479bed419ad0ec -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
```

## dropped_merge_unchecked calls:[bash <tree>/bin/gh-shim/gh api graphql -f o=o -f r=r -F n=7 -f h=dfc3e110a3c1be91cdc5225f471cd48332ae967e -f query=query($o: String!, $r: String!, $n: Int!, $h: GitObjectID!) { rateLimit { remaining limit resetAt } repository(owner: $o, name: $r) { pullRequest(number: $n) { headRefOid mergeable baseRefName state changedFiles headRefName } object(oid: $h) { ...C } } } fragment C on Commit { oid statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename ... on CheckRun { databaseId name status conclusion permalink } ... on StatusContext { context state targetUrl } } } } checkSuites(first: 100) { totalCount nodes { status conclusion workflowRun { databaseId event url file { path } } } } }] gh api graphql -f o=o -f r=r -F n=7 -f h=dfc3e110a3c1be91cdc5225f471cd48332ae967e -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}

```diff
^
+gh api graphql -f o=o -f r=r -F n=7 -f h=dfc3e110a3c1be91cdc5225f471cd48332ae967e -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
```

## go_paths_agentenv calls:[bash <tree>/bin/gh-shim/gh api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query($o: String!, $r: String!, $n: Int!, $h: GitObjectID!) { rateLimit { remaining limit resetAt } repository(owner: $o, name: $r) { pullRequest(number: $n) { headRefOid mergeable baseRefName state changedFiles headRefName } object(oid: $h) { ...C } } } fragment C on Commit { oid statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename ... on CheckRun { databaseId name status conclusion permalink } ... on StatusContext { context state targetUrl } } } } checkSuites(first: 100) { totalCount nodes { status conclusion workflowRun { databaseId event url file { path } } } } }] gh api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}

```diff
^
+gh api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
```

## go_paths_guard calls:[bash <tree>/bin/gh-shim/gh api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query($o: String!, $r: String!, $n: Int!, $h: GitObjectID!) { rateLimit { remaining limit resetAt } repository(owner: $o, name: $r) { pullRequest(number: $n) { headRefOid mergeable baseRefName state changedFiles headRefName } object(oid: $h) { ...C } } } fragment C on Commit { oid statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename ... on CheckRun { databaseId name status conclusion permalink } ... on StatusContext { context state targetUrl } } } } checkSuites(first: 100) { totalCount nodes { status conclusion workflowRun { databaseId event url file { path } } } } }] gh api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}

```diff
^
+gh api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
```

## go_paths_merge calls:[bash <tree>/bin/gh-shim/gh api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query($o: String!, $r: String!, $n: Int!, $h: GitObjectID!) { rateLimit { remaining limit resetAt } repository(owner: $o, name: $r) { pullRequest(number: $n) { headRefOid mergeable baseRefName state changedFiles headRefName } object(oid: $h) { ...C } } } fragment C on Commit { oid statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename ... on CheckRun { databaseId name status conclusion permalink } ... on StatusContext { context state targetUrl } } } } checkSuites(first: 100) { totalCount nodes { status conclusion workflowRun { databaseId event url file { path } } } } }] gh api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}

```diff
^
+gh api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
```

## go_paths_plugin calls:[bash <tree>/bin/gh-shim/gh api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query($o: String!, $r: String!, $n: Int!, $h: GitObjectID!) { rateLimit { remaining limit resetAt } repository(owner: $o, name: $r) { pullRequest(number: $n) { headRefOid mergeable baseRefName state changedFiles headRefName } object(oid: $h) { ...C } } } fragment C on Commit { oid statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename ... on CheckRun { databaseId name status conclusion permalink } ... on StatusContext { context state targetUrl } } } } checkSuites(first: 100) { totalCount nodes { status conclusion workflowRun { databaseId event url file { path } } } } }] gh api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}

```diff
^
+gh api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
```

## go_paths_release calls:[bash <tree>/bin/gh-shim/gh api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query($o: String!, $r: String!, $n: Int!, $h: GitObjectID!) { rateLimit { remaining limit resetAt } repository(owner: $o, name: $r) { pullRequest(number: $n) { headRefOid mergeable baseRefName state changedFiles headRefName } object(oid: $h) { ...C } } } fragment C on Commit { oid statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename ... on CheckRun { databaseId name status conclusion permalink } ... on StatusContext { context state targetUrl } } } } checkSuites(first: 100) { totalCount nodes { status conclusion workflowRun { databaseId event url file { path } } } } }] gh api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}

```diff
^
+gh api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
```

## merge_board calls:[bash <tree>/bin/gh-shim/gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query($o: String!, $r: String!, $n: Int!, $h: GitObjectID!) { rateLimit { remaining limit resetAt } repository(owner: $o, name: $r) { pullRequest(number: $n) { headRefOid mergeable baseRefName state changedFiles headRefName } object(oid: $h) { ...C } } } fragment C on Commit { oid statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename ... on CheckRun { databaseId name status conclusion permalink } ... on StatusContext { context state targetUrl } } } } checkSuites(first: 100) { totalCount nodes { status conclusion workflowRun { databaseId event url file { path } } } } }] gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}

```diff
^
+gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
```

## merge_direct calls:[bash <tree>/bin/gh-shim/gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query($o: String!, $r: String!, $n: Int!, $h: GitObjectID!) { rateLimit { remaining limit resetAt } repository(owner: $o, name: $r) { pullRequest(number: $n) { headRefOid mergeable baseRefName state changedFiles headRefName } object(oid: $h) { ...C } } } fragment C on Commit { oid statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename ... on CheckRun { databaseId name status conclusion permalink } ... on StatusContext { context state targetUrl } } } } checkSuites(first: 100) { totalCount nodes { status conclusion workflowRun { databaseId event url file { path } } } } }] gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}

```diff
^
+gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
```

## merge_elsewhere calls:[bash <tree>/bin/gh-shim/gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query($o: String!, $r: String!, $n: Int!, $h: GitObjectID!) { rateLimit { remaining limit resetAt } repository(owner: $o, name: $r) { pullRequest(number: $n) { headRefOid mergeable baseRefName state changedFiles headRefName } object(oid: $h) { ...C } } } fragment C on Commit { oid statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename ... on CheckRun { databaseId name status conclusion permalink } ... on StatusContext { context state targetUrl } } } } checkSuites(first: 100) { totalCount nodes { status conclusion workflowRun { databaseId event url file { path } } } } }] gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}

```diff
^
+gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
```

## merge_queue calls:[bash <tree>/bin/gh-shim/gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query($o: String!, $r: String!, $n: Int!, $h: GitObjectID!) { rateLimit { remaining limit resetAt } repository(owner: $o, name: $r) { pullRequest(number: $n) { headRefOid mergeable baseRefName state changedFiles headRefName } object(oid: $h) { ...C } } } fragment C on Commit { oid statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename ... on CheckRun { databaseId name status conclusion permalink } ... on StatusContext { context state targetUrl } } } } checkSuites(first: 100) { totalCount nodes { status conclusion workflowRun { databaseId event url file { path } } } } }] gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}

```diff
^
+gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
```

## merge_red_main calls:[bash <tree>/bin/gh-shim/gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query($o: String!, $r: String!, $n: Int!, $h: GitObjectID!) { rateLimit { remaining limit resetAt } repository(owner: $o, name: $r) { pullRequest(number: $n) { headRefOid mergeable baseRefName state changedFiles headRefName } object(oid: $h) { ...C } } } fragment C on Commit { oid statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename ... on CheckRun { databaseId name status conclusion permalink } ... on StatusContext { context state targetUrl } } } } checkSuites(first: 100) { totalCount nodes { status conclusion workflowRun { databaseId event url file { path } } } } }] gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}

```diff
^
+gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
```
