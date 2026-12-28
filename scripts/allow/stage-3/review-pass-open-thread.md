---
story: review-pass-open-thread
kind: fix
---

# review --head and _pr-ready --merge read the PR's review threads again

`swarm.sh review --head` reads each PR's review-bot threads (`_review-threads`) before it changes anything, and `_pr-ready --merge` (`review.AtMerge`) reads them just before `swarm.sh merge` asks GitHub.
Each read is one more `gh api graphql` call of the threads query, with its line in `gh.log`, `.swarm/gh-calls.tsv` and the foreground's calls.
No fixture's thread read finds an open thread, so nothing else changes.
The dropped fixtures added later (tests/diff_fixtures_dropped.sh) make the same read, in merge before gh pr merge and in review --head once the head is taken.
The merge_base_* fixtures (tests/diff_fixtures_merge_base.sh, added after this story merged) make the same one read, so the tag run against a tag before this story covers it here.
The merge_union_* fixtures (tests/diff_fixtures_merge_union.sh, added after this story merged) make the same one read, so the tag run against a tag before this story covers it here.
merge_flaky and merge_board_flaky (tests/diff_fixtures_fix_main.sh, added after this story merged) make the same one read, so the tag run against a tag before this story covers it here.
So do the merge_*reconcile_fail fixtures (tests/diff_fixtures_merge_after.sh, added after this story merged).
The review fixtures (tests/diff_fixtures_review.sh, added after this story merged) make the same read at each review --head that reaches it, so the tag run against a tag before this story covers it here; in review_head, the open bot thread and the threads that cannot be read now refuse the review (exit 1, no board-state file, the refusal's review line in events.tsv), where the tag passed both.
The merge routes fixtures (tests/diff_fixtures_merge_routes.sh, added after this story merged) cross the same change, so the tag run against a tag before this story covers it here.
The close_start_merge and close_start_no_dir_conductor fixtures (tests/diff_fixtures_close_idle_start.sh, added after this story merged) make the same one read, so the tag run against a tag before this story covers it here.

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

## close_start_merge file:<root>/gh.log

```diff
 pr view https://github.com/o/r/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
```

## close_start_merge file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## close_start_merge calls:fg

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## close_start_no_dir_conductor file:<root>/gh.log

```diff
 pr view https://github.com/o/r/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
```

## close_start_no_dir_conductor file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## close_start_no_dir_conductor calls:fg

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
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

## dropped_merge_head_carried file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## dropped_merge_head_carried calls:fg

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## dropped_merge_head_clean file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## dropped_merge_head_clean calls:fg

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## dropped_merge_head_space_clean file:<root>/a b/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## dropped_merge_head_space_clean calls:fg

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## dropped_merge_list_moved file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## dropped_merge_list_moved calls:fg

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## dropped_merge_no_merge file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## dropped_merge_no_merge calls:fg

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## dropped_review_head_carried file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh review	api repos/o/r/actions/runs	rest	paginate	0
+<time>	-	swarm.sh review	api graphql	graphql	-	0
```

## dropped_review_head_carried calls:fg

```diff
 gh api --paginate repos/o/r/actions/runs\?head_sha=f9ec6b876a6e3a7f217f4c1108073567bcf69e9f\&per_page=100
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## dropped_review_head_clean file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh review	api repos/o/r/actions/runs	rest	paginate	0
+<time>	-	swarm.sh review	api graphql	graphql	-	0
```

## dropped_review_head_clean calls:fg

```diff
 gh api --paginate repos/o/r/actions/runs\?head_sha=1d360f8b43a3ba13d12912f0b63c87704708d90b\&per_page=100
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## dropped_review_head_space_clean file:<root>/a b/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh review	api repos/o/r/actions/runs	rest	paginate	0
+<time>	-	swarm.sh review	api graphql	graphql	-	0
```

## dropped_review_head_space_clean calls:fg

```diff
 gh api --paginate repos/o/r/actions/runs\?head_sha=1d360f8b43a3ba13d12912f0b63c87704708d90b\&per_page=100
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

allow outcomes-pr-cache-widen (the PR of story/outcomes-pr-cache-widen, stage, stage-3): 0 of 39 hunks applied, 39 skipped as their fixture did not run
allow lead-queue-merge-costs (the PR of story/lead-queue-merge-costs, fix, stage-3): 0 of 2 hunks applied, 2 skipped as their fixture did not run
allow merge-rate-limit-wait (the PR of story/merge-rate-limit-wait, fix, stage-3): 0 of 3 hunks applied, 3 skipped as their fixture did not run
allow outcomes-merge-fields (the PR of story/outcomes-merge-fields, stage, stage-3): 0 of 72 hunks applied, 72 skipped as their fixture did not run
allow tidy-minutes-30 (the PR of story/tidy-minutes-30, stage, stage-3): 0 of 4 hunks applied, 4 skipped as their fixture did not run
allow stopped-line-told (the PR of story/stopped-line-told, stage, stage-3): 0 of 4 hunks applied, 4 skipped as their fixture did not run
allow collect-exit-steps (#2083, fix, stage-3): 0 of 4 hunks applied, 4 skipped as their fixture did not run
allow test-cap-load-gate (the PR of story/test-cap-load-gate, stage, stage-3): 0 of 2 hunks applied, 2 skipped as their fixture did not run
allow review-wait-spans (the PR of story/review-wait-spans, stage, stage-3): 0 of 17 hunks applied, 17 skipped as their fixture did not run
allow tidy-watcher-close (the PR of story/tidy-watcher-close, fix, stage-3): 0 of 12 hunks applied, 12 skipped as their fixture did not run
allow patch-hold (the PR of story/patch-hold, stage, stage-3): 0 of 34 hunks applied, 34 skipped as their fixture did not run
allow review-wait-section (the PR of story/review-wait-section, stage, stage-3): 0 of 44 hunks applied, 44 skipped as their fixture did not run
allow dataset-pr-cache (the PR of story/dataset-pr-cache, stage, stage-3): 0 of 12 hunks applied, 12 skipped as their fixture did not run
allow stable-command (the PR of story/stable-command, stage, stage-3): 0 of 1 hunks applied, 1 skipped as their fixture did not run
allow grants-held-lines (the PR of story/grants-held-lines, stage, stage-3): 0 of 23 hunks applied, 23 skipped as their fixture did not run
allow review-thread-merge-line (the PR of story/review-thread-merge-line, fix, stage-3): 0 of 30 hunks applied, 30 skipped as their fixture did not run
allow undecided-input-stop (#2106, fix, stage-3): 0 of 11 hunks applied, 11 skipped as their fixture did not run
allow merge-red-base-bash (the PR of story/merge-red-base-bash, fix, stage-3): 0 of 42 hunks applied, 42 skipped as their fixture did not run
allow brief-push-after-codex (the PR of story/brief-push-after-codex, fix, stage-3): 0 of 19 hunks applied, 19 skipped as their fixture did not run
allow review-required-handoff (the PR of story/review-required-handoff, fix, stage-3): 0 of 24 hunks applied, 24 skipped as their fixture did not run
allow red-main-story-repo (the PR of story/red-main-story-repo, fix, stage-3): 0 of 1 hunks applied, 1 skipped as their fixture did not run
allow to-lead-notes (#2130, fix, stage-3): 0 of 8 hunks applied, 8 skipped as their fixture did not run
allow review-base-merge-pull (#2135, fix, stage-3): 0 of 11 hunks applied, 11 skipped as their fixture did not run
allow review-brief-held-reason (the PR of story/review-brief-held-reason, stage, stage-3): 0 of 11 hunks applied, 11 skipped as their fixture did not run
allow build-exists-origin (the PR of story/build-exists-origin, fix, stage-3): 0 of 8 hunks applied, 8 skipped as their fixture did not run
allow grants-money-hold (the PR of story/grants-money-hold, stage, stage-3): 0 of 5 hunks applied, 5 skipped as their fixture did not run
allow lead-claim-cmd (the PR of story/lead-claim-cmd, stage, stage-3): 0 of 1 hunks applied, 1 skipped as their fixture did not run
allow lead-take-back (the PR of story/lead-take-back, stage, stage-3): 0 of 1 hunks applied, 1 skipped as their fixture did not run
allow review-pass-open-thread (the PR of story/review-pass-open-thread, fix, stage-3): 0 of 119 hunks applied, 119 skipped as their fixture did not run
allow base-merge-pull-head (#2210, fix, stage-3): 0 of 8 hunks applied, 8 skipped as their fixture did not run
allow version-update-need-binary (the PR of story/version-update-need-binary, fix, stage-3): 0 of 2 hunks applied, 2 skipped as their fixture did not run
allow split-critic-seconds (the PR of story/split-critic-seconds, fix, stage-3): 0 of 9 hunks applied, 9 skipped as their fixture did not run
allow done-status-on-move (#2109, fix, stage-3): 0 of 1 hunks applied, 1 skipped as their fixture did not run
allow guard-cd-line-prompts (#2131, fix, stage-3): 0 of 3 hunks applied, 3 skipped as their fixture did not run
allow board-pr-bounds (#2278, fix, stage-3): 0 of 14 hunks applied, 14 skipped as their fixture did not run
allow workspaces-go (#2290, stage, stage-3): 0 of 2 hunks applied, 2 skipped as their fixture did not run
allow intervene-port (#2289, stage, stage-3): 0 of 1 hunks applied, 1 skipped as their fixture did not run
allow red-scan-switch (the PR of story/red-scan-switch, stage, stage-3): 0 of 11 hunks applied, 11 skipped as their fixture did not run
allow agent-field-go (the PR of story/agent-field-go, stage, stage-3): 0 of 1 hunks applied, 1 skipped as their fixture did not run
allow free-name-go (the PR of story/free-name-go, stage, stage-3): 0 of 4 hunks applied, 4 skipped as their fixture did not run
allow release-docs-switch (the PR of story/release-docs-switch, stage, stage-3): 0 of 9 hunks applied, 9 skipped as their fixture did not run
allow release-confirm-switch (the PR of story/release-confirm-switch, stage, stage-3): 0 of 70 hunks applied, 70 skipped as their fixture did not run
allow release-reads-switch (the PR of story/release-reads-switch, stage, stage-3): 0 of 50 hunks applied, 50 skipped as their fixture did not run
allow release-grant-switch (the PR of story/release-grant-switch, stage, stage-3): 0 of 5 hunks applied, 5 skipped as their fixture did not run
allow release-check-switch (the PR of story/release-check-switch, stage, stage-3): 0 of 139 hunks applied, 139 skipped as their fixture did not run
allow watch-switch (the PR of story/watch-switch, stage, stage-3): 0 of 38 hunks applied, 38 skipped as their fixture did not run
allow name-clash-all-starts (the PR of story/name-clash-all-starts, fix, stage-3): 0 of 32 hunks applied, 32 skipped as their fixture did not run
allow wait-pr-switch (the PR of story/wait-pr-switch, stage, stage-3): 0 of 8 hunks applied, 8 skipped as their fixture did not run

## merge_union_resolved file:<root>/gh.log

```diff
 pr view https://github.com/o/r/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
```

## merge_union_resolved file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## merge_union_resolved calls:fg

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## merge_union_other_file file:<root>/gh.log

```diff
 pr view https://github.com/o/r/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
```

## merge_union_other_file file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## merge_union_other_file calls:fg

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## merge_union_pull_first file:<root>/gh.log

```diff
 pr view https://github.com/o/r/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
```

## merge_union_pull_first file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## merge_union_pull_first calls:fg

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## merge_union_push_refused file:<root>/gh.log

```diff
 pr view https://github.com/o/r/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
```

## merge_union_push_refused file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## merge_union_push_refused calls:fg

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## merge_flaky file:<root>/gh.log

```diff
 pr view https://github.com/o/r/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
```

## merge_flaky file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## merge_flaky calls:fg

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## merge_board_flaky file:<root>/gh.log

```diff
 pr view https://github.com/o/r/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
```

## merge_board_flaky file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## merge_board_flaky calls:fg

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## merge_board_reconcile_fail file:<root>/gh.log

```diff
 pr view https://github.com/o/r/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
```

## merge_board_reconcile_fail file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## merge_board_reconcile_fail calls:fg

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## merge_reconcile_fail file:<root>/gh.log

```diff
 pr view https://github.com/o/r/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
```

## merge_reconcile_fail file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## merge_reconcile_fail calls:fg

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## merge_elsewhere_reconcile_fail file:<root>/gh.log

```diff
 pr view https://github.com/o/r/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
```

## merge_elsewhere_reconcile_fail file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## merge_elsewhere_reconcile_fail calls:fg

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## review_held file:<root>/gh.log

```diff
^
 pr list --repo o/r --head story/hh --state open --json url
 pr view 7 --repo o/r --json headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
```

```diff
 api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
 pr list --repo o/r --head story/hh --state open --json url
 pr view 7 --repo o/r --json headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
```

## review_held file:<root>/proj/.swarm/gh-calls.tsv

```diff
^
 <time>	-	swarm.sh review	pr list	graphql	-	0
 <time>	-	swarm.sh review	pr view	graphql	-	0
+<time>	-	swarm.sh review	api graphql	graphql	-	0
```

```diff
 <time>	-	swarm.sh review	api graphql	graphql	-	0
 <time>	-	swarm.sh review	pr list	graphql	-	0
 <time>	-	swarm.sh review	pr view	graphql	-	0
+<time>	-	swarm.sh review	api graphql	graphql	-	0
```

## review_held calls:fg

```diff
^
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## review_head stdout

```diff
-review: thread https://github.com/o/r/pull/7
-exit=0
+swarm: review: thread is unchanged, as https://github.com/o/r/pull/7 has a review bot's thread open: open review-bot thread: a.go:12: _Potential issue_ (coderabbitai, thread T1); send it to the builder as a round, as the review agent's last gate does, then review the new head
+exit=1
```

```diff
-review: unread https://github.com/o/r/pull/7
-exit=0
+swarm: review: unread is unchanged, as the review threads of https://github.com/o/r/pull/7 cannot be read (could not read the review threads of https://github.com/o/r/pull/7: gh api graphql failed (exit 1): gh: HTTP 502), so whether a review bot's thread is open is unknown; run swarm.sh review again
+exit=1
```

## review_head files

```diff
-written <root>/proj/.swarm/board-state/stories/thread
-written <root>/proj/.swarm/board-state/stories/unread
```

## review_head file:<root>/gh.log

```diff
 pr list --repo o/r --head story/at --state open --json url
 pr view 7 --repo o/r --json headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
```

```diff
 api repos/o/r/contents/.github/workflows?ref=ec3683ba4181edcfa8bf0733805424e4124328c5
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
```

```diff
 api repos/o/r/contents/.github/workflows?ref=eec0b8eac82c2f93d49ec8c6253b04833904447e
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
```

```diff
 pr view 7 --repo old/r --json headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=old -f name=r -F number=7
```

```diff
 pr list --repo o/r --head story/thread --state open --json url
 pr view 7 --repo o/r --json headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
```

```diff
 pr list --repo o/r --head story/unread --state open --json url
 pr view 7 --repo o/r --json headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
```

  b writes no such file: a files hunk that drops its written line drops its content too
  b writes no such file: a files hunk that drops its written line drops its content too
## review_head file:<root>/proj/.swarm/events.tsv

```diff
-<time>	review-finished	thread	-	ok ~~ round=1 verdict=pass version=<version>
-<time>	review	thread	-	ok (https://github.com/o/r/pull/7) ~~ round=1 verdict=pass version=<version>
-<time>	review-finished	unread	-	ok ~~ round=1 verdict=pass version=<version>
-<time>	review	unread	-	ok (https://github.com/o/r/pull/7) ~~ round=1 verdict=pass version=<version>
+<time>	review	thread	-	review: thread is unchanged, as https://github.com/o/r/pull/7 has a review bot's thread open: open review-bot thread: a.go:12: _Potential issue_ (coderabbitai, thread T1); send it to the builder as a round, as the review agent's last gate does, then review the new head ~~ version=<version>
+<time>	review	unread	-	review: unread is unchanged, as the review threads of https://github.com/o/r/pull/7 cannot be read (could not read the review threads of https://github.com/o/r/pull/7: gh api graphql failed (exit 1): gh: HTTP 502), so whether a review bot's thread is open is unknown; run swarm.sh review again ~~ version=<version>
```

## review_head file:<root>/proj/.swarm/gh-calls.tsv

```diff
^
 <time>	-	swarm.sh review	pr list	graphql	-	0
 <time>	-	swarm.sh review	pr view	graphql	-	0
+<time>	-	swarm.sh review	api graphql	graphql	-	0
```

```diff
 <time>	-	swarm.sh review	api graphql	graphql	-	0
 <time>	-	swarm.sh review	pr list	graphql	-	0
 <time>	-	swarm.sh review	pr view	graphql	-	0
 <time>	-	swarm.sh review	pr view	graphql	-	0
 <time>	-	swarm.sh review	api repos/o/r/commits/:id/check-runs	rest	paginate	0
 <time>	-	swarm.sh review	api repos/o/r/commits/:id/status	rest	paginate	0
 <time>	-	swarm.sh review	api repos/o/r/commits/refs/pull/:id/merge	rest	-	1
 <time>	-	swarm.sh review	api repos/o/r/contents/.github/workflows	rest	-	0
+<time>	-	swarm.sh review	api graphql	graphql	-	0
```

```diff
 <time>	-	swarm.sh review	api repos/o/r/contents/.github/workflows	rest	-	0
 <time>	-	swarm.sh review	api graphql	graphql	-	0
 <time>	-	swarm.sh review	pr list	graphql	-	0
 <time>	-	swarm.sh review	pr view	graphql	-	0
 <time>	-	swarm.sh review	pr view	graphql	-	0
 <time>	-	swarm.sh review	api repos/o/r/commits/:id/check-runs	rest	paginate	0
 <time>	-	swarm.sh review	api repos/o/r/commits/:id/status	rest	paginate	0
 <time>	-	swarm.sh review	api repos/o/r/commits/refs/pull/:id/merge	rest	-	1
 <time>	-	swarm.sh review	api repos/o/r/contents/.github/workflows	rest	-	0
+<time>	-	swarm.sh review	api graphql	graphql	-	0
```

```diff
 <time>	-	swarm.sh review	repo view	graphql	-	0
 <time>	-	swarm.sh review	pr view	graphql	-	0
+<time>	-	swarm.sh review	api graphql	graphql	-	0
```

```diff
 <time>	-	swarm.sh review	repo view	graphql	-	0
 <time>	-	swarm.sh review	pr view	graphql	-	0
 <time>	-	swarm.sh review	api graphql	graphql	-	0
 <time>	-	swarm.sh review	pr list	graphql	-	0
 <time>	-	swarm.sh review	pr view	graphql	-	0
+<time>	-	swarm.sh review	api graphql	graphql	-	0
```

```diff
 <time>	-	swarm.sh review	api graphql	graphql	-	0
 <time>	-	swarm.sh review	pr list	graphql	-	0
 <time>	-	swarm.sh review	pr view	graphql	-	0
 <time>	-	swarm.sh review	api graphql	graphql	-	0
 <time>	-	swarm.sh review	pr list	graphql	-	0
 <time>	-	swarm.sh review	pr view	graphql	-	0
+<time>	-	swarm.sh review	api graphql	graphql	-	1
```

## review_head calls:fg

```diff
^
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

```diff
 gh api repos/o/r/contents/.github/workflows\?ref=ec3683ba4181edcfa8bf0733805424e4124328c5
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

```diff
 gh api repos/o/r/contents/.github/workflows\?ref=eec0b8eac82c2f93d49ec8c6253b04833904447e
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

```diff
 gh repo view old/r --json nameWithOwner --jq .nameWithOwner
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=old -f name=r -F number=7
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## review_decline file:<root>/gh.log

```diff
 pr view 7 --repo o/r --json headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
```

## review_decline file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh review	pr view	graphql	-	0
+<time>	-	swarm.sh review	api graphql	graphql	-	0
```

## review_decline calls:fg

```diff
^
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## merge_admin_recheck file:<root>/gh.log

```diff
 pr view https://github.com/o/r/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
```

## merge_admin_recheck file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api repos/o/r/commits/:id/status	rest	paginate	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## merge_admin_recheck calls:fg

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## merge_lead file:<root>/gh.log

```diff
 pr view https://github.com/o/r/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
```

## merge_lead file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## merge_lead calls:fg

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## merge_queue_bad file:<root>/gh.log

```diff
 pr view https://github.com/o/r/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
```

## merge_queue_bad file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	repo view	graphql	-	0
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## merge_queue_bad calls:fg

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## merge_release_queue file:<root>/gh.log

```diff
 pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## merge_release_queue file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## merge_release_queue calls:fg

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
```

## merge_grant_case file:<root>/gh.log

```diff
 pr view https://github.com/o/r/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
```

## merge_grant_case file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## merge_grant_case calls:fg

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```

## merge_red_base file:<root>/gh.log

```diff
 pr view https://github.com/o/r/pull/7 --json state,isDraft,headRefOid
+api graphql --hostname github.com -f query=query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } } -f owner=o -f name=r -F number=7
```

## merge_red_base file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
 <time>	-	swarm.sh merge	pr view	graphql	-	0
+<time>	-	swarm.sh merge	api graphql	graphql	-	0
```

## merge_red_base calls:fg

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
+gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
```
