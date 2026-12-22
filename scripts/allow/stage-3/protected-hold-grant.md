---
story: protected-hold-grant
kind: fix
---

# A protected path in another case of letters waits on the user under a merge grant, whatever merge_protected says

Under merge = human, story_files hands the grant's protected hold the PR's files at the pin whatever merge_protected says, where it handed them over only when merge_protected was not off.
The grant lookup reads the paths as written, so in fx_merge_grant_case (Hooks/x.sh under an HLD granting merge, merge_protected = off) it passed the PR and the base merged it.
The hold reads the paths in any case of letters and under off lifts none, so the head holds it: `held: s changes Hooks/x.sh, which only the user merges; the user merges it`, with hold=protected, exit 1, the item's protected: record, and none of the merge's calls past the grant step.

## merge_grant_case stdout

```diff
-merged: https://github.com/o/r/pull/7 (squash, head 1111111, merge commit aaaaaaa); waiting for CI on main
-main-ci: ok
-deleted: <root>/proj/docs/stories/s.md
```

## merge_grant_case stderr

```diff
 swarm: merge: the GraphQL read of o/r failed (gh: Not Found (HTTP 404)), so polls read it by REST until one succeeds
+swarm: merge: held: s changes Hooks/x.sh, which only the user merges; the user merges it
```

## merge_grant_case exit

```diff
-0
+1
```

## merge_grant_case files

```diff
-deleted <root>/proj/docs/stories/s.md
-written <root>/agents.log
```

```diff
-written <root>/fx/7777777777777777777777777777777777777777.checks.n
-written <root>/fx/7777777777777777777777777777777777777777.status.n
-written <root>/fx/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa.checks.n
-written <root>/fx/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa.runs.n
-written <root>/fx/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa.status.n
-written <root>/fx/branch.n
-written <root>/fx/commit.main.n
```

```diff
-written <root>/fx/mergecommit
-written <root>/fx/mq.n
```

```diff
-written <root>/fx/rules.n
-written <root>/fx/state
-written <root>/fx/wf.ci.yml.n
```

```diff
-written <root>/fx/workflows.n
```

```diff
 written <root>/gh.log
+written <root>/proj/.swarm/board-state/stories/s
```

## merge_grant_case file:<root>/fx/files.n

```diff
-3
+2
```

## merge_grant_case file:<root>/gh.log

```diff
-repo view o/r --json squashMergeAllowed,mergeCommitAllowed,rebaseMergeAllowed
-api graphql -f o=o -f r=r -f b=main -f query=query($o: String!, $r: String!, $b: String!) { repository(owner: $o, name: $r) { mergeQueue(branch: $b) { id } } }
-pr view https://github.com/o/r/pull/7 --json state,isDraft,headRefOid
-api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
-api repos/o/r/compare/1111111111111111111111111111111111111111...main
-api --jq .sha repos/o/r/commits/main
-api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs?per_page=100
-api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status?per_page=100
-pr merge 7 --repo o/r --squash --match-head-commit 1111111111111111111111111111111111111111
-pr view 7 --repo o/r --json state,mergeCommit
-api --paginate repos/o/r/rules/branches/main?per_page=100
-api repos/o/r/branches/main/protection
-api repos/o/r/contents/.github/workflows?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
-api -H Accept: application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
-api --paginate repos/o/r/pulls/7/files?per_page=100
-api --paginate repos/o/r/actions/runs?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa&per_page=100
-api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs?per_page=100
-api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status?per_page=100
-pr view https://github.com/o/r/pull/7 --json state
```

## merge_grant_case file:<root>/proj/.swarm/board-state/stories/s

```diff
^
+protected: https://github.com/o/r/pull/7 1111111111111111111111111111111111111111 <epoch> Hooks/x.sh
+protected@base:
```

## merge_grant_case file:<root>/proj/.swarm/events.tsv

```diff
-<time>	merge	s	-	ok ~~ version=<version>
-<time>	main-ci	s	-	ok ~~ version=<version>
-<time>	reconcile	s	-	ok (finished) ~~ version=<version>
+<time>	merge	s	-	held: s changes Hooks/x.sh, which only the user merges; the user merges it ~~ hold=protected version=<version>
```

## merge_grant_case file:<root>/proj/.swarm/gh-calls.tsv

```diff
-<time>	-	swarm.sh merge	repo view	graphql	-	0
-<time>	-	swarm.sh merge	api graphql	graphql	-	0
-<time>	-	swarm.sh merge	pr view	graphql	-	0
-<time>	-	swarm.sh merge	api graphql	graphql	-	0
-<time>	-	swarm.sh merge	api repos/o/r/compare/:id	rest	-	0
-<time>	-	swarm.sh merge	api repos/o/r/commits/main	rest	-	0
-<time>	-	swarm.sh merge	api repos/o/r/commits/:id/check-runs	rest	paginate	0
-<time>	-	swarm.sh merge	api repos/o/r/commits/:id/status	rest	paginate	0
-<time>	-	swarm.sh merge	pr merge	graphql	-	0
-<time>	-	swarm.sh merge	pr view	graphql	-	0
-<time>	-	swarm.sh merge	api repos/o/r/rules/branches/main	rest	paginate	0
-<time>	-	swarm.sh merge	api repos/o/r/branches/main/protection	rest	-	1
-<time>	-	swarm.sh merge	api repos/o/r/contents/.github/workflows	rest	-	0
-<time>	-	swarm.sh merge	api repos/o/r/contents/.github/workflows/ci.yml	rest	-	0
-<time>	-	swarm.sh merge	api repos/o/r/pulls/:id/files	rest	paginate	0
-<time>	-	swarm.sh merge	api repos/o/r/actions/runs	rest	paginate	0
-<time>	-	swarm.sh merge	api repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs	rest	paginate	0
-<time>	-	swarm.sh merge	api repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status	rest	paginate	0
-<time>	-	swarm.sh merge	pr view	graphql	-	0
```

## merge_grant_case calls:fg

```diff
-gh repo view o/r --json squashMergeAllowed\,mergeCommitAllowed\,rebaseMergeAllowed
-gh api graphql -f o=o -f r=r -f b=main -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$b:\ String\!\)\ \{\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ mergeQueue\(branch:\ \$b\)\ \{\ id\ \}\ \}\ \}
-gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
-gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
-gh api repos/o/r/compare/1111111111111111111111111111111111111111...main
-gh api --jq .sha repos/o/r/commits/main
-gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs\?per_page=100
-gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status\?per_page=100
-gh pr merge 7 --repo o/r --squash --match-head-commit 1111111111111111111111111111111111111111
-gh pr view 7 --repo o/r --json state\,mergeCommit
-gh api --paginate repos/o/r/rules/branches/main\?per_page=100
-gh api repos/o/r/branches/main/protection
-gh api repos/o/r/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
-gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
-gh api --paginate repos/o/r/pulls/7/files\?per_page=100
-gh api --paginate repos/o/r/actions/runs\?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\&per_page=100
-gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs\?per_page=100
-gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
-gh pr view https://github.com/o/r/pull/7 --json state
-herdr agent list
```
