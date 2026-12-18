---
story: review-pass-open-thread
kind: fix
---

# review --head and _pr-ready --merge read the PR's review threads again

`swarm.sh review --head` reads each PR's review-bot threads (`_review-threads`) before it changes anything, and `_pr-ready --merge` (`review.AtMerge`) reads them just before `swarm.sh merge` asks GitHub.
Each read is one more `gh api graphql` call of the threads query, with its line in `gh.log`, `.swarm/gh-calls.tsv` and the foreground's calls.
No fixture's thread read finds an open thread, so nothing else changes.
The merge_base_* fixtures (tests/diff_fixtures_merge_base.sh, added after this story merged) make the same one read, so the tag run against a tag before this story covers it here.

## ci_gate_review_head file:<root>/gh.log

```diff
 api repos/o/r/contents/.github/workflows?ref=3ca465c2b1b594823a4cb53f1b1c8e858c77b772
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
```

## ci_gate_review_head file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh review	api repos/o/r/contents/.github/workflows	rest	-	0
+<time>	-	swarm.sh review	api graphql	graphql	-	0
```

## ci_gate_review_head calls:fg

```diff
 gh api repos/o/r/contents/.github/workflows\?ref=3ca465c2b1b594823a4cb53f1b1c8e858c77b772
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## dropped_merge_own_story file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## dropped_merge_own_story calls:fg

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## merge_base_board_other file:<root>/gh.log

```diff
 pr view https://github.com/o/other/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=other -F number=7
```

## merge_base_board_other file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## merge_base_board_other calls:fg

```diff
 gh pr view https://github.com/o/other/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=other -F number=7
```

## merge_base_board_own file:<root>/gh.log

```diff
 pr view https://github.com/o/r/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
```

## merge_base_board_own file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## merge_base_board_own calls:fg

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## merge_base_compare_fails file:<root>/gh.log

```diff
 pr view https://github.com/o/r/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
```

## merge_base_compare_fails file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## merge_base_compare_fails calls:fg

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## merge_base_head_moved file:<root>/gh.log

```diff
 pr view https://github.com/o/r/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
```

## merge_base_head_moved file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## merge_base_head_moved calls:fg

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## merge_base_landed_admin file:<root>/gh.log

```diff
 pr view https://github.com/o/r/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
```

## merge_base_landed_admin file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api repos/o/r/commits/:id/status	rest	paginate	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## merge_base_landed_admin calls:fg

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## merge_base_nudged file:<root>/gh.log

```diff
 pr view https://github.com/o/r/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
```

## merge_base_nudged file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## merge_base_nudged calls:fg

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## merge_base_pulled file:<root>/gh.log

```diff
 pr view https://github.com/o/r/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
```

## merge_base_pulled file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## merge_base_pulled calls:fg

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## merge_base_red file:<root>/gh.log

```diff
 pr view https://github.com/o/r/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
```

## merge_base_red file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## merge_base_red calls:fg

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## merge_base_rounds file:<root>/gh.log

```diff
 pr view https://github.com/o/r/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
```

## merge_base_rounds file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## merge_base_rounds calls:fg

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## merge_base_second_round file:<root>/gh.log

```diff
 pr view https://github.com/o/r/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
```

## merge_base_second_round file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## merge_base_second_round calls:fg

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## merge_base_tell_fails file:<root>/gh.log

```diff
 pr view https://github.com/o/r/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
```

## merge_base_tell_fails file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## merge_base_tell_fails calls:fg

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## merge_base_unchecked file:<root>/gh.log

```diff
 pr view https://github.com/o/r/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
```

## merge_base_unchecked file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## merge_base_unchecked calls:fg

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## merge_base_update_fails file:<root>/gh.log

```diff
 pr view https://github.com/o/r/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
```

## merge_base_update_fails file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## merge_base_update_fails calls:fg

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## merge_board file:<root>/gh.log

```diff
 pr view https://github.com/o/r/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
```

## merge_board file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## merge_board calls:fg

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## merge_direct file:<root>/gh.log

```diff
 pr view https://github.com/o/r/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
```

## merge_direct file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## merge_direct calls:fg

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## merge_elsewhere file:<root>/gh.log

```diff
 pr view https://github.com/o/r/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
```

## merge_elsewhere file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## merge_elsewhere calls:fg

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## merge_queue file:<root>/gh.log

```diff
 pr view https://github.com/o/r/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
```

## merge_queue file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## merge_queue calls:fg

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## merge_readers_code file:<root>/gh.log

```diff
 pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## merge_readers_code file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api repos/ashourixyz/swarm-dev/compare/:id	rest	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## merge_readers_code calls:fg

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## merge_readers_unprotected file:<root>/gh.log

```diff
 pr view https://github.com/o/r/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
```

## merge_readers_unprotected file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## merge_readers_unprotected calls:fg

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## merge_red_main file:<root>/gh.log

```diff
 pr view https://github.com/o/r/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
```

## merge_red_main file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## merge_red_main calls:fg

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## release_confirm_ahead_off_base file:<root>/gh.log

```diff
 pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_confirm_ahead_off_base file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## release_confirm_ahead_off_base calls:fg

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_confirm_draft file:<root>/gh.log

```diff
 pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_confirm_draft file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## release_confirm_draft calls:fg

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_confirm_lacks_file file:<root>/gh.log

```diff
 pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_confirm_lacks_file file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## release_confirm_lacks_file calls:fg

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_confirm_later_tag file:<root>/gh.log

```diff
 pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_confirm_later_tag file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## release_confirm_later_tag calls:fg

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_confirm_no_tag file:<root>/gh.log

```diff
 pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_confirm_no_tag file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## release_confirm_no_tag calls:fg

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_confirm_not_uploaded file:<root>/gh.log

```diff
 pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_confirm_not_uploaded file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## release_confirm_not_uploaded calls:fg

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_confirm_off_base file:<root>/gh.log

```diff
 pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_confirm_off_base file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## release_confirm_off_base calls:fg

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_confirm_pre_ahead file:<root>/gh.log

```diff
 pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_confirm_pre_ahead file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## release_confirm_pre_ahead calls:fg

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_confirm_pre_behind file:<root>/gh.log

```diff
 pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_confirm_pre_behind file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## release_confirm_pre_behind calls:fg

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_confirm_pre_unread file:<root>/gh.log

```diff
 pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_confirm_pre_unread file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## release_confirm_pre_unread calls:fg

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_confirm_queue_later_tag file:<root>/gh.log

```diff
 pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_confirm_queue_later_tag file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## release_confirm_queue_later_tag calls:fg

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_moved file:<root>/gh.log

```diff
 pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_moved file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## release_moved calls:fg

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_parent_no_fetch file:<root>/gh.log

```diff
 pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_parent_no_fetch file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## release_parent_no_fetch calls:fg

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_parent_other file:<root>/gh.log

```diff
 pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_parent_other file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## release_parent_other calls:fg

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_parent_unread_gh file:<root>/gh.log

```diff
 pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_parent_unread_gh file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## release_parent_unread_gh calls:fg

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_parent_unread_log file:<root>/gh.log

```diff
 pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_parent_unread_log file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## release_parent_unread_log calls:fg

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_queue_101 file:<root>/gh.log

```diff
 pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_queue_101 file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## release_queue_101 calls:fg

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_queue_no_entries file:<root>/gh.log

```diff
 pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_queue_no_entries file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## release_queue_no_entries calls:fg

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_queue_other file:<root>/gh.log

```diff
 pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_queue_other file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## release_queue_other calls:fg

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_queue_read_fails file:<root>/gh.log

```diff
 pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_queue_read_fails file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## release_queue_read_fails calls:fg

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_queue_warning file:<root>/gh.log

```diff
 pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_queue_warning file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## release_queue_warning calls:fg

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_upgrade_ci_red file:<root>/gh.log

```diff
 pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_upgrade_ci_red file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## release_upgrade_ci_red calls:fg

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_upgrade_cut_short file:<root>/gh.log

```diff
 pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_upgrade_cut_short file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## release_upgrade_cut_short calls:fg

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_upgrade_list_fails file:<root>/gh.log

```diff
 pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_upgrade_list_fails file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## release_upgrade_list_fails calls:fg

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_upgrade_market_fails file:<root>/gh.log

```diff
 pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_upgrade_market_fails file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## release_upgrade_market_fails calls:fg

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_upgrade_moves file:<root>/gh.log

```diff
 pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_upgrade_moves file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## release_upgrade_moves calls:fg

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_upgrade_no_copy file:<root>/gh.log

```diff
 pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_upgrade_no_copy file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## release_upgrade_no_copy calls:fg

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_upgrade_no_install file:<root>/gh.log

```diff
 pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_upgrade_no_install file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## release_upgrade_no_install calls:fg

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_upgrade_not_own file:<root>/gh.log

```diff
 pr view https://github.com/o/r/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
```

## release_upgrade_not_own file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## release_upgrade_not_own calls:fg

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```
## release_upgrade_not_run file:<root>/gh.log

```diff
 pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_upgrade_not_run file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## release_upgrade_not_run calls:fg

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_upgrade_two_installs file:<root>/gh.log

```diff
 pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## release_upgrade_two_installs file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## release_upgrade_two_installs calls:fg

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
```
