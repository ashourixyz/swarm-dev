---
story: base-update-switch
kind: stage
---

# merge_base_update runs in Go

merge_base_update is now glue around one binary_run line: the binary's `_base-update` entry (cmd/swarm/base_update.go, internal/merge's BaseUpdate and NewHeadCheck) makes the request to merge the base in and every read after it.
bash read the PR's head, the new head's commit and the base's head with `within <wait> gh ... | json ...`, gh on the left of a pipe, which the run places as a background step of its own, and the compare of the second parent with the base's head the same way.
The Go makes the same calls, with the same arguments and in the same order, in the foreground, right after the request to merge the base in.
So on every fixture that has GitHub merge the base in, each of those reads moves from its own step to calls:fg.
On the list-file conflict fixtures (diff_fixtures_merge_union.sh), the read of the PR's head after GitHub's 422 moves the same way, to just after the request, before the isCrossRepository read union-switch's entry moved there.
Nothing else changes: the stdout, stderr, exit and every file the run writes are the same.
The merge routes fixtures (tests/diff_fixtures_merge_routes.sh, added after this story merged) cross the same change, so the tag run against a tag before this story covers it here.

## merge_base_board_other calls:fg

```diff
 gh api repos/o/other/compare/1111111111111111111111111111111111111111...main
 gh repo view <root>/origin.git --json nameWithOwner
 gh api -X PUT -f expected_head_sha=1111111111111111111111111111111111111111 repos/o/other/pulls/7/update-branch
+gh pr view 7 --repo o/other --json headRefOid
+gh api repos/o/other/commits/3333333333333333333333333333333333333333
+gh api repos/o/other/branches/main
 gh api repos/o/other/compare/1111111111111111111111111111111111111111...3333333333333333333333333333333333333333
 gh api repos/o/other/compare/1111111111111111111111111111111111111111...bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb
 gh api repos/o/other/compare/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb...1111111111111111111111111111111111111111
```

## merge_base_board_other calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/other/pull/7] gh api repos/o/other/branches/main

```diff
-gh api repos/o/other/branches/main
```

## merge_base_board_other calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/other/pull/7] gh api repos/o/other/commits/3333333333333333333333333333333333333333

```diff
-gh api repos/o/other/commits/3333333333333333333333333333333333333333
```

## merge_base_board_other calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/other/pull/7] gh pr view 7 --repo o/other --json headRefOid

```diff
-gh pr view 7 --repo o/other --json headRefOid
```

## merge_base_pulled calls:fg

```diff
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
 gh api repos/o/r/compare/8d5c02e030f2b90d449eae658c4e4487c5c28891...main
 gh api -X PUT -f expected_head_sha=8d5c02e030f2b90d449eae658c4e4487c5c28891 repos/o/r/pulls/7/update-branch
+gh pr view 7 --repo o/r --json headRefOid
+gh api repos/o/r/commits/4bcf0e0d0fd173b23ed0c6adb9f8095851a749af
+gh api repos/o/r/branches/main
 gh api repos/o/r/compare/8d5c02e030f2b90d449eae658c4e4487c5c28891...4bcf0e0d0fd173b23ed0c6adb9f8095851a749af
 gh api repos/o/r/compare/8d5c02e030f2b90d449eae658c4e4487c5c28891...eed13c1a776e056576bbbe2d7f0b8d82e72736f7
 gh api repos/o/r/compare/eed13c1a776e056576bbbe2d7f0b8d82e72736f7...8d5c02e030f2b90d449eae658c4e4487c5c28891
```

## merge_base_pulled calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api repos/o/r/branches/main

```diff
-gh api repos/o/r/branches/main
```

## merge_base_pulled calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api repos/o/r/commits/4bcf0e0d0fd173b23ed0c6adb9f8095851a749af

```diff
-gh api repos/o/r/commits/4bcf0e0d0fd173b23ed0c6adb9f8095851a749af
```

## merge_base_pulled calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json headRefOid

```diff
-gh pr view 7 --repo o/r --json headRefOid
```

## merge_base_nudged calls:fg

```diff
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
 gh api repos/o/r/compare/8d5c02e030f2b90d449eae658c4e4487c5c28891...main
 gh api -X PUT -f expected_head_sha=8d5c02e030f2b90d449eae658c4e4487c5c28891 repos/o/r/pulls/7/update-branch
+gh pr view 7 --repo o/r --json headRefOid
+gh api repos/o/r/commits/4bcf0e0d0fd173b23ed0c6adb9f8095851a749af
+gh api repos/o/r/branches/main
 gh api repos/o/r/compare/8d5c02e030f2b90d449eae658c4e4487c5c28891...4bcf0e0d0fd173b23ed0c6adb9f8095851a749af
 gh api repos/o/r/compare/8d5c02e030f2b90d449eae658c4e4487c5c28891...eed13c1a776e056576bbbe2d7f0b8d82e72736f7
 gh api repos/o/r/compare/eed13c1a776e056576bbbe2d7f0b8d82e72736f7...8d5c02e030f2b90d449eae658c4e4487c5c28891
```

## merge_base_nudged calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api repos/o/r/branches/main

```diff
-gh api repos/o/r/branches/main
```

## merge_base_nudged calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api repos/o/r/commits/4bcf0e0d0fd173b23ed0c6adb9f8095851a749af

```diff
-gh api repos/o/r/commits/4bcf0e0d0fd173b23ed0c6adb9f8095851a749af
```

## merge_base_nudged calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json headRefOid

```diff
-gh pr view 7 --repo o/r --json headRefOid
```

## merge_base_tell_fails calls:fg

```diff
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
 gh api repos/o/r/compare/8d5c02e030f2b90d449eae658c4e4487c5c28891...main
 gh api -X PUT -f expected_head_sha=8d5c02e030f2b90d449eae658c4e4487c5c28891 repos/o/r/pulls/7/update-branch
+gh pr view 7 --repo o/r --json headRefOid
+gh api repos/o/r/commits/4bcf0e0d0fd173b23ed0c6adb9f8095851a749af
+gh api repos/o/r/branches/main
 gh api repos/o/r/compare/8d5c02e030f2b90d449eae658c4e4487c5c28891...4bcf0e0d0fd173b23ed0c6adb9f8095851a749af
 gh api repos/o/r/compare/8d5c02e030f2b90d449eae658c4e4487c5c28891...eed13c1a776e056576bbbe2d7f0b8d82e72736f7
 gh api repos/o/r/compare/eed13c1a776e056576bbbe2d7f0b8d82e72736f7...8d5c02e030f2b90d449eae658c4e4487c5c28891
```

## merge_base_tell_fails calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api repos/o/r/branches/main

```diff
-gh api repos/o/r/branches/main
```

## merge_base_tell_fails calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api repos/o/r/commits/4bcf0e0d0fd173b23ed0c6adb9f8095851a749af

```diff
-gh api repos/o/r/commits/4bcf0e0d0fd173b23ed0c6adb9f8095851a749af
```

## merge_base_tell_fails calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json headRefOid

```diff
-gh pr view 7 --repo o/r --json headRefOid
```

## merge_base_unchecked calls:fg

```diff
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
 gh api repos/o/r/compare/1111111111111111111111111111111111111111...main
 gh api -X PUT -f expected_head_sha=1111111111111111111111111111111111111111 repos/o/r/pulls/7/update-branch
+gh pr view 7 --repo o/r --json headRefOid
+gh api repos/o/r/commits/3333333333333333333333333333333333333333
```

## merge_base_unchecked calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api repos/o/r/commits/3333333333333333333333333333333333333333

```diff
-gh api repos/o/r/commits/3333333333333333333333333333333333333333
```

## merge_base_unchecked calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json headRefOid

```diff
-gh pr view 7 --repo o/r --json headRefOid
```

## merge_base_red calls:fg

```diff
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
 gh api repos/o/r/compare/1111111111111111111111111111111111111111...main
 gh api -X PUT -f expected_head_sha=1111111111111111111111111111111111111111 repos/o/r/pulls/7/update-branch
+gh pr view 7 --repo o/r --json headRefOid
+gh api repos/o/r/commits/3333333333333333333333333333333333333333
+gh api repos/o/r/branches/main
 gh api repos/o/r/compare/1111111111111111111111111111111111111111...3333333333333333333333333333333333333333
 gh api repos/o/r/compare/1111111111111111111111111111111111111111...bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb
 gh api repos/o/r/compare/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb...1111111111111111111111111111111111111111
```

## merge_base_red calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api repos/o/r/branches/main

```diff
-gh api repos/o/r/branches/main
```

## merge_base_red calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api repos/o/r/commits/3333333333333333333333333333333333333333

```diff
-gh api repos/o/r/commits/3333333333333333333333333333333333333333
```

## merge_base_red calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json headRefOid

```diff
-gh pr view 7 --repo o/r --json headRefOid
```

## merge_base_second_round calls:fg

```diff
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
 gh api repos/o/r/compare/1111111111111111111111111111111111111111...main
 gh api -X PUT -f expected_head_sha=1111111111111111111111111111111111111111 repos/o/r/pulls/7/update-branch
+gh pr view 7 --repo o/r --json headRefOid
+gh api repos/o/r/commits/3333333333333333333333333333333333333333
+gh api repos/o/r/branches/main
+gh api repos/o/r/compare/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb...dddddddddddddddddddddddddddddddddddddddd
 gh api repos/o/r/compare/1111111111111111111111111111111111111111...3333333333333333333333333333333333333333
 gh api repos/o/r/compare/1111111111111111111111111111111111111111...bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb
 gh api repos/o/r/compare/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb...1111111111111111111111111111111111111111
```

```diff
 gh pr view 7 --repo o/r --json state\,headRefOid
 gh api repos/o/r/compare/3333333333333333333333333333333333333333...main
 gh api -X PUT -f expected_head_sha=3333333333333333333333333333333333333333 repos/o/r/pulls/7/update-branch
+gh pr view 7 --repo o/r --json headRefOid
+gh api repos/o/r/commits/4444444444444444444444444444444444444444
+gh api repos/o/r/branches/main
 gh api repos/o/r/compare/3333333333333333333333333333333333333333...4444444444444444444444444444444444444444
 gh api repos/o/r/compare/3333333333333333333333333333333333333333...dddddddddddddddddddddddddddddddddddddddd
 gh api repos/o/r/compare/dddddddddddddddddddddddddddddddddddddddd...3333333333333333333333333333333333333333
```

## merge_base_second_round calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api repos/o/r/branches/main

```diff
-gh api repos/o/r/branches/main
```

## merge_base_second_round calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api repos/o/r/branches/main #2

```diff
-gh api repos/o/r/branches/main
```

## merge_base_second_round calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api repos/o/r/commits/3333333333333333333333333333333333333333

```diff
-gh api repos/o/r/commits/3333333333333333333333333333333333333333
```

## merge_base_second_round calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api repos/o/r/commits/4444444444444444444444444444444444444444

```diff
-gh api repos/o/r/commits/4444444444444444444444444444444444444444
```

## merge_base_second_round calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api repos/o/r/compare/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb...dddddddddddddddddddddddddddddddddddddddd

```diff
-gh api repos/o/r/compare/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb...dddddddddddddddddddddddddddddddddddddddd
```

## merge_base_second_round calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json headRefOid

```diff
-gh pr view 7 --repo o/r --json headRefOid
```

## merge_base_second_round calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json headRefOid #2

```diff
-gh pr view 7 --repo o/r --json headRefOid
```

## merge_base_landed_admin calls:fg

```diff
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
 gh api repos/o/r/compare/1111111111111111111111111111111111111111...main
 gh api -X PUT -f expected_head_sha=1111111111111111111111111111111111111111 repos/o/r/pulls/7/update-branch
+gh pr view 7 --repo o/r --json headRefOid
+gh api repos/o/r/commits/3333333333333333333333333333333333333333
+gh api repos/o/r/branches/main
 gh api repos/o/r/compare/1111111111111111111111111111111111111111...3333333333333333333333333333333333333333
 gh api repos/o/r/compare/1111111111111111111111111111111111111111...bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb
 gh api repos/o/r/compare/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb...1111111111111111111111111111111111111111
```

## merge_base_landed_admin calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api repos/o/r/branches/main

```diff
-gh api repos/o/r/branches/main
```

## merge_base_landed_admin calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api repos/o/r/commits/3333333333333333333333333333333333333333

```diff
-gh api repos/o/r/commits/3333333333333333333333333333333333333333
```

## merge_base_landed_admin calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json headRefOid

```diff
-gh pr view 7 --repo o/r --json headRefOid
```

## merge_base_head_moved calls:fg

```diff
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
 gh api repos/o/r/compare/1111111111111111111111111111111111111111...main
 gh api -X PUT -f expected_head_sha=1111111111111111111111111111111111111111 repos/o/r/pulls/7/update-branch
+gh pr view 7 --repo o/r --json headRefOid
+gh api repos/o/r/commits/3333333333333333333333333333333333333333
+gh api repos/o/r/branches/main
 gh api repos/o/r/compare/1111111111111111111111111111111111111111...3333333333333333333333333333333333333333
 gh api repos/o/r/compare/1111111111111111111111111111111111111111...bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb
 gh api repos/o/r/compare/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb...1111111111111111111111111111111111111111
```

## merge_base_head_moved calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api repos/o/r/branches/main

```diff
-gh api repos/o/r/branches/main
```

## merge_base_head_moved calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api repos/o/r/commits/3333333333333333333333333333333333333333

```diff
-gh api repos/o/r/commits/3333333333333333333333333333333333333333
```

## merge_base_head_moved calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json headRefOid

```diff
-gh pr view 7 --repo o/r --json headRefOid
```

## merge_base_rounds calls:fg

```diff
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
 gh api repos/o/r/compare/1111111111111111111111111111111111111111...main
 gh api -X PUT -f expected_head_sha=1111111111111111111111111111111111111111 repos/o/r/pulls/7/update-branch
+gh pr view 7 --repo o/r --json headRefOid
+gh api repos/o/r/commits/3333333333333333333333333333333333333333
+gh api repos/o/r/branches/main
+gh api repos/o/r/compare/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb...eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee
 gh api repos/o/r/compare/1111111111111111111111111111111111111111...3333333333333333333333333333333333333333
 gh api repos/o/r/compare/1111111111111111111111111111111111111111...bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb
 gh api repos/o/r/compare/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb...1111111111111111111111111111111111111111
```

```diff
 gh pr view 7 --repo o/r --json state\,headRefOid
 gh api repos/o/r/compare/3333333333333333333333333333333333333333...main
 gh api -X PUT -f expected_head_sha=3333333333333333333333333333333333333333 repos/o/r/pulls/7/update-branch
+gh pr view 7 --repo o/r --json headRefOid
+gh api repos/o/r/commits/4444444444444444444444444444444444444444
+gh api repos/o/r/branches/main
+gh api repos/o/r/compare/dddddddddddddddddddddddddddddddddddddddd...eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee
 gh api repos/o/r/compare/3333333333333333333333333333333333333333...4444444444444444444444444444444444444444
 gh api repos/o/r/compare/3333333333333333333333333333333333333333...dddddddddddddddddddddddddddddddddddddddd
 gh api repos/o/r/compare/dddddddddddddddddddddddddddddddddddddddd...3333333333333333333333333333333333333333
```

```diff
 gh pr view 7 --repo o/r --json state\,headRefOid
 gh api repos/o/r/compare/4444444444444444444444444444444444444444...main
 gh api -X PUT -f expected_head_sha=4444444444444444444444444444444444444444 repos/o/r/pulls/7/update-branch
+gh pr view 7 --repo o/r --json headRefOid
+gh api repos/o/r/commits/5555555555555555555555555555555555555555
+gh api repos/o/r/branches/main
 gh api repos/o/r/compare/4444444444444444444444444444444444444444...5555555555555555555555555555555555555555
 gh api repos/o/r/compare/4444444444444444444444444444444444444444...eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee
 gh api repos/o/r/compare/eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee...4444444444444444444444444444444444444444
```

## merge_base_rounds calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api repos/o/r/branches/main

```diff
-gh api repos/o/r/branches/main
```

## merge_base_rounds calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api repos/o/r/branches/main #2

```diff
-gh api repos/o/r/branches/main
```

## merge_base_rounds calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api repos/o/r/branches/main #3

```diff
-gh api repos/o/r/branches/main
```

## merge_base_rounds calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api repos/o/r/commits/3333333333333333333333333333333333333333

```diff
-gh api repos/o/r/commits/3333333333333333333333333333333333333333
```

## merge_base_rounds calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api repos/o/r/commits/4444444444444444444444444444444444444444

```diff
-gh api repos/o/r/commits/4444444444444444444444444444444444444444
```

## merge_base_rounds calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api repos/o/r/commits/5555555555555555555555555555555555555555

```diff
-gh api repos/o/r/commits/5555555555555555555555555555555555555555
```

## merge_base_rounds calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api repos/o/r/compare/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb...eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee

```diff
-gh api repos/o/r/compare/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb...eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee
```

## merge_base_rounds calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api repos/o/r/compare/dddddddddddddddddddddddddddddddddddddddd...eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee

```diff
-gh api repos/o/r/compare/dddddddddddddddddddddddddddddddddddddddd...eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee
```

## merge_base_rounds calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json headRefOid

```diff
-gh pr view 7 --repo o/r --json headRefOid
```

## merge_base_rounds calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json headRefOid #2

```diff
-gh pr view 7 --repo o/r --json headRefOid
```

## merge_base_rounds calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json headRefOid #3

```diff
-gh pr view 7 --repo o/r --json headRefOid
```

## merge_union_resolved calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json headRefOid

```diff
-gh pr view 7 --repo o/r --json headRefOid
```

## merge_union_resolved calls:fg

```diff
 gh api -X PUT -f expected_head_sha=a80ceae5c43c69d5a05113b4da391a5281e936dd repos/o/r/pulls/7/update-branch
+gh pr view 7 --repo o/r --json headRefOid
```

## merge_union_other_file calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json headRefOid

```diff
-gh pr view 7 --repo o/r --json headRefOid
```

## merge_union_other_file calls:fg

```diff
 gh api -X PUT -f expected_head_sha=aca8ef535101a3d5b503eefc1349b70cb488ba6f repos/o/r/pulls/7/update-branch
+gh pr view 7 --repo o/r --json headRefOid
```

## merge_union_pull_first calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json headRefOid

```diff
-gh pr view 7 --repo o/r --json headRefOid
```

## merge_union_pull_first calls:fg

```diff
 gh api -X PUT -f expected_head_sha=134852b0d3d60f8a1ae2ed700b3f155add7748ce repos/o/r/pulls/7/update-branch
+gh pr view 7 --repo o/r --json headRefOid
```

## merge_union_push_refused calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json headRefOid

```diff
-gh pr view 7 --repo o/r --json headRefOid
```

## merge_union_push_refused calls:fg

```diff
 gh api -X PUT -f expected_head_sha=a80ceae5c43c69d5a05113b4da391a5281e936dd repos/o/r/pulls/7/update-branch
+gh pr view 7 --repo o/r --json headRefOid
```

## merge_elsewhere calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api repos/o/r/branches/main

```diff
-gh api repos/o/r/branches/main
```

## merge_elsewhere calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api repos/o/r/commits/3333333333333333333333333333333333333333

```diff
-gh api repos/o/r/commits/3333333333333333333333333333333333333333
```

## merge_elsewhere calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json headRefOid

```diff
-gh pr view 7 --repo o/r --json headRefOid
```

## merge_elsewhere calls:fg

```diff
 gh api -X PUT -f expected_head_sha=1111111111111111111111111111111111111111 repos/o/r/pulls/7/update-branch
+gh pr view 7 --repo o/r --json headRefOid
+gh api repos/o/r/commits/3333333333333333333333333333333333333333
+gh api repos/o/r/branches/main
```

## merge_elsewhere_reconcile_fail calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api repos/o/r/branches/main

```diff
-gh api repos/o/r/branches/main
```

## merge_elsewhere_reconcile_fail calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api repos/o/r/commits/3333333333333333333333333333333333333333

```diff
-gh api repos/o/r/commits/3333333333333333333333333333333333333333
```

## merge_elsewhere_reconcile_fail calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json headRefOid

```diff
-gh pr view 7 --repo o/r --json headRefOid
```

## merge_elsewhere_reconcile_fail calls:fg

```diff
 gh api -X PUT -f expected_head_sha=1111111111111111111111111111111111111111 repos/o/r/pulls/7/update-branch
+gh pr view 7 --repo o/r --json headRefOid
+gh api repos/o/r/commits/3333333333333333333333333333333333333333
+gh api repos/o/r/branches/main
```

## merge_admin_recheck calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api repos/o/r/branches/main

```diff
-gh api repos/o/r/branches/main
```

## merge_admin_recheck calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api repos/o/r/commits/3333333333333333333333333333333333333333

```diff
-gh api repos/o/r/commits/3333333333333333333333333333333333333333
```

## merge_admin_recheck calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json headRefOid

```diff
-gh pr view 7 --repo o/r --json headRefOid
```

## merge_admin_recheck calls:fg

```diff
 gh api -X PUT -f expected_head_sha=1111111111111111111111111111111111111111 repos/o/r/pulls/7/update-branch
+gh pr view 7 --repo o/r --json headRefOid
+gh api repos/o/r/commits/3333333333333333333333333333333333333333
+gh api repos/o/r/branches/main
```
