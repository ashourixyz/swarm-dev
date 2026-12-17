---
story: release-docs-switch
pr: 2346
kind: stage
---

# A Docs: none line whose reason is one accented letter passes, as it did with macOS's awk

The story moves release_docs to the binary's `_reader release-docs`, whose Docs: none check (internal/release's docsNone) counts the reason's length in bytes, as macOS's awk and mawk did.
On fx_release_docs_line_e_acute the reason is `é`, one letter in two bytes.
The diff-run job's awk (Ubuntu's gawk, in the runner's UTF-8 locale) counted it as one character, so bash refused the release.
The binary passes the Docs: none line, as bash did on macOS, and merge goes on to the head's checks, where the fixture's one red check stops it.
Every other release_docs fixture gives the same lines on both trees.

## release_docs_line_e_acute stderr

```diff
-swarm: merge: --release: bin/x changed since v1.2.0 but README.md, AGENTS.md and docs/ did not: land a docs PR first, or give the PR body a line 'Docs: none — ' and why no doc changes (a '- ' or '* ' bullet before it, or - or -- for the dash, also do; not in a ``` block or a > quote)
+swarm: merge: the GraphQL read of ashourixyz/swarm-dev failed (gh: Not Found (HTTP 404)), so polls read it by REST until one succeeds
+swarm: merge: the head 1111111 is not green: test (failure) https://github.com/o/r/runs/test
```

## release_docs_line_e_acute files

```diff
+written <root>/fx/1111111111111111111111111111111111111111.checks.n
+written <root>/fx/1111111111111111111111111111111111111111.status.n
 written <root>/fx/files.n
+written <root>/fx/poll.n
 written <root>/fx/wf.plugin.json.1111111111111111111111111111111111111111.n
 written <root>/fx/wf.plugin.json.n
 written <root>/gh.log
```

## release_docs_line_e_acute file:<root>/fx/1111111111111111111111111111111111111111.checks.n

```diff
^
+1
```

## release_docs_line_e_acute file:<root>/fx/1111111111111111111111111111111111111111.status.n

```diff
^
+1
```

## release_docs_line_e_acute file:<root>/fx/poll.n

```diff
^
+1
```

## release_docs_line_e_acute file:<root>/gh.log

```diff
 api -H Accept: application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json?ref=04350d4db256bd4c0ecbdf393a271906bcb49802
 api -H Accept: application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json?ref=1111111111111111111111111111111111111111
 pr view 7 --repo ashourixyz/swarm-dev --json body
+api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query($o: String!, $r: String!, $n: Int!, $h: GitObjectID!) { rateLimit { remaining limit resetAt } repository(owner: $o, name: $r) { pullRequest(number: $n) { headRefOid mergeable baseRefName state changedFiles headRefName } object(oid: $h) { ...C } } } fragment C on Commit { oid statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename ... on CheckRun { databaseId name status conclusion permalink } ... on StatusContext { context state targetUrl } } } } checkSuites(first: 100) { totalCount nodes { status conclusion workflowRun { databaseId event url file { path } } } } }
+api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/check-runs?per_page=100
+api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/status?per_page=100
```

## release_docs_line_e_acute file:<root>/proj/.swarm/events.tsv

```diff
-<time>	merge	https://github.com/ashourixyz/swarm-dev/pull/7	-	--release: bin/x changed since v1.2.0 but README.md, AGENTS.md and docs/ did not: land a docs PR first, or give the PR body a line 'Docs: none — ' and why no doc changes (a '- ' or '* ' bullet before it, or - or -- for the dash, also do; not in a ``` block or a > quote) ~~ version=<version>
+<time>	merge	https://github.com/ashourixyz/swarm-dev/pull/7	-	the head 1111111 is not green: test (failure) https://github.com/o/r/runs/test ~~ version=<version>
```

## release_docs_line_e_acute file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json	rest	-	0
 <time>	-	swarm.sh merge	api repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json	rest	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	1
+<time>	-	swarm.sh merge	api repos/ashourixyz/swarm-dev/commits/:id/check-runs	rest	paginate	0
+<time>	-	swarm.sh merge	api repos/ashourixyz/swarm-dev/commits/:id/status	rest	paginate	0
```

## release_docs_line_e_acute calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=04350d4db256bd4c0ecbdf393a271906bcb49802
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
+gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
+gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/status\?per_page=100
```
