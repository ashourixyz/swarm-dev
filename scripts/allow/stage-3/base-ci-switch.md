---
story: base-ci-switch
kind: stage
---

# base_ci's wait and base_pr_now's read run in Go

bash's base_ci ran `( binary_run wait-pr ... ) 2>&1 | tee <file>`, and base_pr_now ran `within ... gh pr view ... | json ...`.
Each gh call ran on the left of a pipe, which the run places as a background step of its own.
Now base_ci runs the binary's _base-ci entry, which runs wait-pr's loop in process, in a subshell it waits on at once, and base_pr_now runs _base-pr-now in a command substitution.
They make the same calls, with the same arguments and in the same order, on the foreground path.
So each fixture's wait calls and its PR read after the wait move from their own steps to calls:fg, after the calls before them.
The fixtures are diff_fixtures_merge_base.sh's that wait on a new head, merge_elsewhere, and diff_fixtures_merge_union.sh's merge_union_resolved and merge_union_pull_first.
merge_elsewhere_reconcile_fail (tests/diff_fixtures_merge_after.sh, added after this story merged) runs on merge_elsewhere's project, so its calls move the same way.
stdout, stderr, exit and files are the same.
The merge routes fixtures (tests/diff_fixtures_merge_routes.sh, added after this story merged) cross the same change, so the tag run against a tag before this story covers it here.

## merge_base_board_other calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/other/pull/7] gh api graphql -f o=o -f r=other -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}

```diff
-gh api graphql -f o=o -f r=other -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
-gh pr view 7 --repo o/other --json headRefOid\,mergeable\,baseRefName\,state\,changedFiles\,headRefName -q \[.headRefOid\,\ .mergeable\,\ .baseRefName\,\ .state\,\ \(.changedFiles\ \|\ tostring\)\,\ .headRefName\]\ \|\ join\(\"\ \"\)
-gh api graphql -f o=o -f r=other -F n=7 -f h=3333333333333333333333333333333333333333 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
-gh api --paginate repos/o/other/commits/3333333333333333333333333333333333333333/check-runs\?per_page=100 -i
-gh api --paginate repos/o/other/commits/3333333333333333333333333333333333333333/status\?per_page=100 -i
-gh api repos/o/other/commits/refs/pull/7/merge -i
-gh api repos/o/other/contents/.github/workflows\?ref=3333333333333333333333333333333333333333 -i
-gh api -H Accept:\ application/vnd.github.raw repos/o/other/contents/.github/workflows/ci.yml\?ref=3333333333333333333333333333333333333333 -i
-gh api --paginate repos/o/other/actions/workflows\?per_page=100 -i
-gh api repos/o/other/compare/main...3333333333333333333333333333333333333333 -i
```

## merge_base_board_other calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/other/pull/7] gh pr view 7 --repo o/other --json state\,headRefOid

```diff
-gh pr view 7 --repo o/other --json state\,headRefOid
```

## merge_base_board_other calls:fg

```diff
 gh api repos/o/other/compare/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb...1111111111111111111111111111111111111111
+gh api graphql -f o=o -f r=other -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
+gh pr view 7 --repo o/other --json headRefOid\,mergeable\,baseRefName\,state\,changedFiles\,headRefName -q \[.headRefOid\,\ .mergeable\,\ .baseRefName\,\ .state\,\ \(.changedFiles\ \|\ tostring\)\,\ .headRefName\]\ \|\ join\(\"\ \"\)
+gh api graphql -f o=o -f r=other -F n=7 -f h=3333333333333333333333333333333333333333 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
+gh api --paginate repos/o/other/commits/3333333333333333333333333333333333333333/check-runs\?per_page=100 -i
+gh api --paginate repos/o/other/commits/3333333333333333333333333333333333333333/status\?per_page=100 -i
+gh api repos/o/other/commits/refs/pull/7/merge -i
+gh api repos/o/other/contents/.github/workflows\?ref=3333333333333333333333333333333333333333 -i
+gh api -H Accept:\ application/vnd.github.raw repos/o/other/contents/.github/workflows/ci.yml\?ref=3333333333333333333333333333333333333333 -i
+gh api --paginate repos/o/other/actions/workflows\?per_page=100 -i
+gh api repos/o/other/compare/main...3333333333333333333333333333333333333333 -i
+gh pr view 7 --repo o/other --json state\,headRefOid
```

## merge_base_head_moved calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api graphql -f o=o -f r=r -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}

```diff
-gh api graphql -f o=o -f r=r -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
-gh pr view 7 --repo o/r --json headRefOid\,mergeable\,baseRefName\,state\,changedFiles\,headRefName -q \[.headRefOid\,\ .mergeable\,\ .baseRefName\,\ .state\,\ \(.changedFiles\ \|\ tostring\)\,\ .headRefName\]\ \|\ join\(\"\ \"\)
-gh api graphql -f o=o -f r=r -F n=7 -f h=3333333333333333333333333333333333333333 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
-gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/check-runs\?per_page=100 -i
-gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100 -i
-gh api repos/o/r/commits/refs/pull/7/merge -i
-gh api repos/o/r/contents/.github/workflows\?ref=3333333333333333333333333333333333333333 -i
-gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml\?ref=3333333333333333333333333333333333333333 -i
-gh api --paginate repos/o/r/actions/workflows\?per_page=100 -i
-gh api repos/o/r/compare/main...3333333333333333333333333333333333333333 -i
```

## merge_base_head_moved calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json state\,headRefOid

```diff
-gh pr view 7 --repo o/r --json state\,headRefOid
```

## merge_base_head_moved calls:fg

```diff
 gh api repos/o/r/compare/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb...1111111111111111111111111111111111111111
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
+gh pr view 7 --repo o/r --json state\,headRefOid
```

## merge_base_landed_admin calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api graphql -f o=o -f r=r -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}

```diff
-gh api graphql -f o=o -f r=r -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
-gh pr view 7 --repo o/r --json headRefOid\,mergeable\,baseRefName\,state\,changedFiles\,headRefName -q \[.headRefOid\,\ .mergeable\,\ .baseRefName\,\ .state\,\ \(.changedFiles\ \|\ tostring\)\,\ .headRefName\]\ \|\ join\(\"\ \"\)
-gh api graphql -f o=o -f r=r -F n=7 -f h=3333333333333333333333333333333333333333 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
-gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/check-runs\?per_page=100 -i
-gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100 -i
-gh api repos/o/r/commits/refs/pull/7/merge -i
-gh api repos/o/r/contents/.github/workflows\?ref=3333333333333333333333333333333333333333 -i
-gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml\?ref=3333333333333333333333333333333333333333 -i
-gh api --paginate repos/o/r/actions/workflows\?per_page=100 -i
-gh api repos/o/r/compare/main...3333333333333333333333333333333333333333 -i
```

## merge_base_landed_admin calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json state\,headRefOid

```diff
-gh pr view 7 --repo o/r --json state\,headRefOid
```

## merge_base_landed_admin calls:fg

```diff
 gh api repos/o/r/compare/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb...1111111111111111111111111111111111111111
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
+gh pr view 7 --repo o/r --json state\,headRefOid
```

## merge_base_nudged calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api graphql -f o=o -f r=r -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}

```diff
-gh api graphql -f o=o -f r=r -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
-gh pr view 7 --repo o/r --json headRefOid\,mergeable\,baseRefName\,state\,changedFiles\,headRefName -q \[.headRefOid\,\ .mergeable\,\ .baseRefName\,\ .state\,\ \(.changedFiles\ \|\ tostring\)\,\ .headRefName\]\ \|\ join\(\"\ \"\)
-gh api graphql -f o=o -f r=r -F n=7 -f h=4bcf0e0d0fd173b23ed0c6adb9f8095851a749af -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
-gh api --paginate repos/o/r/commits/4bcf0e0d0fd173b23ed0c6adb9f8095851a749af/check-runs\?per_page=100 -i
-gh api --paginate repos/o/r/commits/4bcf0e0d0fd173b23ed0c6adb9f8095851a749af/status\?per_page=100 -i
```

## merge_base_nudged calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json state\,headRefOid

```diff
-gh pr view 7 --repo o/r --json state\,headRefOid
```

## merge_base_nudged calls:fg

```diff
 herdr agent prompt w:s $'From the conductor:\n\nswarm.sh merge had GitHub merge main into your PR\'s branch story/s: its head is now 4bcf0e0d0fd173b23ed0c6adb9f8095851a749af (8d5c02e with main merged in), which your worktree lacks, and merge left your worktree as it is: it has uncommitted changes.\nBefore your next push, run git pull --ff-only origin story/s; a push without it is refused. Commit your changes first if git refuses to pull over them, and if your branch has commits of its own since 8d5c02e, run git pull --no-rebase origin story/s instead.' --wait --until working --until blocked --timeout 60000
+gh api graphql -f o=o -f r=r -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
+gh pr view 7 --repo o/r --json headRefOid\,mergeable\,baseRefName\,state\,changedFiles\,headRefName -q \[.headRefOid\,\ .mergeable\,\ .baseRefName\,\ .state\,\ \(.changedFiles\ \|\ tostring\)\,\ .headRefName\]\ \|\ join\(\"\ \"\)
+gh api graphql -f o=o -f r=r -F n=7 -f h=4bcf0e0d0fd173b23ed0c6adb9f8095851a749af -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
+gh api --paginate repos/o/r/commits/4bcf0e0d0fd173b23ed0c6adb9f8095851a749af/check-runs\?per_page=100 -i
+gh api --paginate repos/o/r/commits/4bcf0e0d0fd173b23ed0c6adb9f8095851a749af/status\?per_page=100 -i
+gh pr view 7 --repo o/r --json state\,headRefOid
```

## merge_base_pulled calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api graphql -f o=o -f r=r -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}

```diff
-gh api graphql -f o=o -f r=r -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
-gh pr view 7 --repo o/r --json headRefOid\,mergeable\,baseRefName\,state\,changedFiles\,headRefName -q \[.headRefOid\,\ .mergeable\,\ .baseRefName\,\ .state\,\ \(.changedFiles\ \|\ tostring\)\,\ .headRefName\]\ \|\ join\(\"\ \"\)
-gh api graphql -f o=o -f r=r -F n=7 -f h=4bcf0e0d0fd173b23ed0c6adb9f8095851a749af -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
-gh api --paginate repos/o/r/commits/4bcf0e0d0fd173b23ed0c6adb9f8095851a749af/check-runs\?per_page=100 -i
-gh api --paginate repos/o/r/commits/4bcf0e0d0fd173b23ed0c6adb9f8095851a749af/status\?per_page=100 -i
-gh api repos/o/r/commits/refs/pull/7/merge -i
-gh api repos/o/r/contents/.github/workflows\?ref=4bcf0e0d0fd173b23ed0c6adb9f8095851a749af -i
-gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml\?ref=4bcf0e0d0fd173b23ed0c6adb9f8095851a749af -i
-gh api --paginate repos/o/r/actions/workflows\?per_page=100 -i
-gh api repos/o/r/compare/main...4bcf0e0d0fd173b23ed0c6adb9f8095851a749af -i
```

## merge_base_pulled calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json state\,headRefOid

```diff
-gh pr view 7 --repo o/r --json state\,headRefOid
```

## merge_base_pulled calls:fg

```diff
 gh api repos/o/r/compare/eed13c1a776e056576bbbe2d7f0b8d82e72736f7...8d5c02e030f2b90d449eae658c4e4487c5c28891
+gh api graphql -f o=o -f r=r -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
+gh pr view 7 --repo o/r --json headRefOid\,mergeable\,baseRefName\,state\,changedFiles\,headRefName -q \[.headRefOid\,\ .mergeable\,\ .baseRefName\,\ .state\,\ \(.changedFiles\ \|\ tostring\)\,\ .headRefName\]\ \|\ join\(\"\ \"\)
+gh api graphql -f o=o -f r=r -F n=7 -f h=4bcf0e0d0fd173b23ed0c6adb9f8095851a749af -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
+gh api --paginate repos/o/r/commits/4bcf0e0d0fd173b23ed0c6adb9f8095851a749af/check-runs\?per_page=100 -i
+gh api --paginate repos/o/r/commits/4bcf0e0d0fd173b23ed0c6adb9f8095851a749af/status\?per_page=100 -i
+gh api repos/o/r/commits/refs/pull/7/merge -i
+gh api repos/o/r/contents/.github/workflows\?ref=4bcf0e0d0fd173b23ed0c6adb9f8095851a749af -i
+gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml\?ref=4bcf0e0d0fd173b23ed0c6adb9f8095851a749af -i
+gh api --paginate repos/o/r/actions/workflows\?per_page=100 -i
+gh api repos/o/r/compare/main...4bcf0e0d0fd173b23ed0c6adb9f8095851a749af -i
+gh pr view 7 --repo o/r --json state\,headRefOid
```

## merge_base_red calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api graphql -f o=o -f r=r -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}

```diff
-gh api graphql -f o=o -f r=r -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
-gh pr view 7 --repo o/r --json headRefOid\,mergeable\,baseRefName\,state\,changedFiles\,headRefName -q \[.headRefOid\,\ .mergeable\,\ .baseRefName\,\ .state\,\ \(.changedFiles\ \|\ tostring\)\,\ .headRefName\]\ \|\ join\(\"\ \"\)
-gh api graphql -f o=o -f r=r -F n=7 -f h=3333333333333333333333333333333333333333 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
-gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/check-runs\?per_page=100 -i
-gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100 -i
```

## merge_base_red calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json state\,headRefOid

```diff
-gh pr view 7 --repo o/r --json state\,headRefOid
```

## merge_base_red calls:fg

```diff
 gh api repos/o/r/compare/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb...1111111111111111111111111111111111111111
+gh api graphql -f o=o -f r=r -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
+gh pr view 7 --repo o/r --json headRefOid\,mergeable\,baseRefName\,state\,changedFiles\,headRefName -q \[.headRefOid\,\ .mergeable\,\ .baseRefName\,\ .state\,\ \(.changedFiles\ \|\ tostring\)\,\ .headRefName\]\ \|\ join\(\"\ \"\)
+gh api graphql -f o=o -f r=r -F n=7 -f h=3333333333333333333333333333333333333333 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
+gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/check-runs\?per_page=100 -i
+gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100 -i
+gh pr view 7 --repo o/r --json state\,headRefOid
```

## merge_base_rounds calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api graphql -f o=o -f r=r -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}

```diff
-gh api graphql -f o=o -f r=r -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
-gh pr view 7 --repo o/r --json headRefOid\,mergeable\,baseRefName\,state\,changedFiles\,headRefName -q \[.headRefOid\,\ .mergeable\,\ .baseRefName\,\ .state\,\ \(.changedFiles\ \|\ tostring\)\,\ .headRefName\]\ \|\ join\(\"\ \"\)
-gh api graphql -f o=o -f r=r -F n=7 -f h=3333333333333333333333333333333333333333 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
-gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/check-runs\?per_page=100 -i
-gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100 -i
-gh api repos/o/r/commits/refs/pull/7/merge -i
-gh api repos/o/r/contents/.github/workflows\?ref=3333333333333333333333333333333333333333 -i
-gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml\?ref=3333333333333333333333333333333333333333 -i
-gh api --paginate repos/o/r/actions/workflows\?per_page=100 -i
-gh api repos/o/r/compare/main...3333333333333333333333333333333333333333 -i
```

## merge_base_rounds calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api graphql -f o=o -f r=r -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \} #2

```diff
-gh api graphql -f o=o -f r=r -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
-gh pr view 7 --repo o/r --json headRefOid\,mergeable\,baseRefName\,state\,changedFiles\,headRefName -q \[.headRefOid\,\ .mergeable\,\ .baseRefName\,\ .state\,\ \(.changedFiles\ \|\ tostring\)\,\ .headRefName\]\ \|\ join\(\"\ \"\)
-gh api graphql -f o=o -f r=r -F n=7 -f h=4444444444444444444444444444444444444444 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
-gh api --paginate repos/o/r/commits/4444444444444444444444444444444444444444/check-runs\?per_page=100 -i
-gh api --paginate repos/o/r/commits/4444444444444444444444444444444444444444/status\?per_page=100 -i
-gh api repos/o/r/commits/refs/pull/7/merge -i
-gh api repos/o/r/contents/.github/workflows\?ref=4444444444444444444444444444444444444444 -i
-gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml\?ref=4444444444444444444444444444444444444444 -i
-gh api --paginate repos/o/r/actions/workflows\?per_page=100 -i
-gh api repos/o/r/compare/main...4444444444444444444444444444444444444444 -i
```

## merge_base_rounds calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api graphql -f o=o -f r=r -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \} #3

```diff
-gh api graphql -f o=o -f r=r -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
-gh pr view 7 --repo o/r --json headRefOid\,mergeable\,baseRefName\,state\,changedFiles\,headRefName -q \[.headRefOid\,\ .mergeable\,\ .baseRefName\,\ .state\,\ \(.changedFiles\ \|\ tostring\)\,\ .headRefName\]\ \|\ join\(\"\ \"\)
-gh api graphql -f o=o -f r=r -F n=7 -f h=5555555555555555555555555555555555555555 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
-gh api --paginate repos/o/r/commits/5555555555555555555555555555555555555555/check-runs\?per_page=100 -i
-gh api --paginate repos/o/r/commits/5555555555555555555555555555555555555555/status\?per_page=100 -i
-gh api repos/o/r/commits/refs/pull/7/merge -i
-gh api repos/o/r/contents/.github/workflows\?ref=5555555555555555555555555555555555555555 -i
-gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml\?ref=5555555555555555555555555555555555555555 -i
-gh api --paginate repos/o/r/actions/workflows\?per_page=100 -i
-gh api repos/o/r/compare/main...5555555555555555555555555555555555555555 -i
```

## merge_base_rounds calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json state\,headRefOid

```diff
-gh pr view 7 --repo o/r --json state\,headRefOid
```

## merge_base_rounds calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json state\,headRefOid #2

```diff
-gh pr view 7 --repo o/r --json state\,headRefOid
```

## merge_base_rounds calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json state\,headRefOid #3

```diff
-gh pr view 7 --repo o/r --json state\,headRefOid
```

## merge_base_rounds calls:fg

```diff
 gh api repos/o/r/compare/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb...1111111111111111111111111111111111111111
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
+gh pr view 7 --repo o/r --json state\,headRefOid
```

```diff
 gh api repos/o/r/compare/dddddddddddddddddddddddddddddddddddddddd...3333333333333333333333333333333333333333
+gh api graphql -f o=o -f r=r -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
+gh pr view 7 --repo o/r --json headRefOid\,mergeable\,baseRefName\,state\,changedFiles\,headRefName -q \[.headRefOid\,\ .mergeable\,\ .baseRefName\,\ .state\,\ \(.changedFiles\ \|\ tostring\)\,\ .headRefName\]\ \|\ join\(\"\ \"\)
+gh api graphql -f o=o -f r=r -F n=7 -f h=4444444444444444444444444444444444444444 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
+gh api --paginate repos/o/r/commits/4444444444444444444444444444444444444444/check-runs\?per_page=100 -i
+gh api --paginate repos/o/r/commits/4444444444444444444444444444444444444444/status\?per_page=100 -i
+gh api repos/o/r/commits/refs/pull/7/merge -i
+gh api repos/o/r/contents/.github/workflows\?ref=4444444444444444444444444444444444444444 -i
+gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml\?ref=4444444444444444444444444444444444444444 -i
+gh api --paginate repos/o/r/actions/workflows\?per_page=100 -i
+gh api repos/o/r/compare/main...4444444444444444444444444444444444444444 -i
+gh pr view 7 --repo o/r --json state\,headRefOid
```

```diff
 gh api repos/o/r/compare/eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee...4444444444444444444444444444444444444444
+gh api graphql -f o=o -f r=r -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
+gh pr view 7 --repo o/r --json headRefOid\,mergeable\,baseRefName\,state\,changedFiles\,headRefName -q \[.headRefOid\,\ .mergeable\,\ .baseRefName\,\ .state\,\ \(.changedFiles\ \|\ tostring\)\,\ .headRefName\]\ \|\ join\(\"\ \"\)
+gh api graphql -f o=o -f r=r -F n=7 -f h=5555555555555555555555555555555555555555 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
+gh api --paginate repos/o/r/commits/5555555555555555555555555555555555555555/check-runs\?per_page=100 -i
+gh api --paginate repos/o/r/commits/5555555555555555555555555555555555555555/status\?per_page=100 -i
+gh api repos/o/r/commits/refs/pull/7/merge -i
+gh api repos/o/r/contents/.github/workflows\?ref=5555555555555555555555555555555555555555 -i
+gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml\?ref=5555555555555555555555555555555555555555 -i
+gh api --paginate repos/o/r/actions/workflows\?per_page=100 -i
+gh api repos/o/r/compare/main...5555555555555555555555555555555555555555 -i
+gh pr view 7 --repo o/r --json state\,headRefOid
```

## merge_base_second_round calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api graphql -f o=o -f r=r -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}

```diff
-gh api graphql -f o=o -f r=r -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
-gh pr view 7 --repo o/r --json headRefOid\,mergeable\,baseRefName\,state\,changedFiles\,headRefName -q \[.headRefOid\,\ .mergeable\,\ .baseRefName\,\ .state\,\ \(.changedFiles\ \|\ tostring\)\,\ .headRefName\]\ \|\ join\(\"\ \"\)
-gh api graphql -f o=o -f r=r -F n=7 -f h=3333333333333333333333333333333333333333 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
-gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/check-runs\?per_page=100 -i
-gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100 -i
-gh api repos/o/r/commits/refs/pull/7/merge -i
-gh api repos/o/r/contents/.github/workflows\?ref=3333333333333333333333333333333333333333 -i
-gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml\?ref=3333333333333333333333333333333333333333 -i
-gh api --paginate repos/o/r/actions/workflows\?per_page=100 -i
-gh api repos/o/r/compare/main...3333333333333333333333333333333333333333 -i
-gh api --paginate repos/o/r/actions/runs\?head_sha=3333333333333333333333333333333333333333\&per_page=100 -i
```

## merge_base_second_round calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api graphql -f o=o -f r=r -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \} #2

```diff
-gh api graphql -f o=o -f r=r -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
-gh pr view 7 --repo o/r --json headRefOid\,mergeable\,baseRefName\,state\,changedFiles\,headRefName -q \[.headRefOid\,\ .mergeable\,\ .baseRefName\,\ .state\,\ \(.changedFiles\ \|\ tostring\)\,\ .headRefName\]\ \|\ join\(\"\ \"\)
-gh api graphql -f o=o -f r=r -F n=7 -f h=4444444444444444444444444444444444444444 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
-gh api --paginate repos/o/r/commits/4444444444444444444444444444444444444444/check-runs\?per_page=100 -i
-gh api --paginate repos/o/r/commits/4444444444444444444444444444444444444444/status\?per_page=100 -i
-gh api repos/o/r/commits/refs/pull/7/merge -i
-gh api repos/o/r/contents/.github/workflows\?ref=4444444444444444444444444444444444444444 -i
-gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml\?ref=4444444444444444444444444444444444444444 -i
-gh api --paginate repos/o/r/actions/workflows\?per_page=100 -i
-gh api repos/o/r/compare/main...4444444444444444444444444444444444444444 -i
```

## merge_base_second_round calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json state\,headRefOid

```diff
-gh pr view 7 --repo o/r --json state\,headRefOid
```

## merge_base_second_round calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json state\,headRefOid #2

```diff
-gh pr view 7 --repo o/r --json state\,headRefOid
```

## merge_base_second_round calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json state\,headRefOid #3

```diff
-gh pr view 7 --repo o/r --json state\,headRefOid
```

## merge_base_second_round calls:fg

```diff
 gh api repos/o/r/compare/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb...1111111111111111111111111111111111111111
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
+gh api --paginate repos/o/r/actions/runs\?head_sha=3333333333333333333333333333333333333333\&per_page=100 -i
+gh pr view 7 --repo o/r --json state\,headRefOid
```

```diff
 gh pr view 7 --repo o/r --json state\,headRefOid
 gh api repos/o/r/compare/3333333333333333333333333333333333333333...main
+gh pr view 7 --repo o/r --json state\,headRefOid
```

```diff
 gh api repos/o/r/compare/dddddddddddddddddddddddddddddddddddddddd...3333333333333333333333333333333333333333
+gh api graphql -f o=o -f r=r -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
+gh pr view 7 --repo o/r --json headRefOid\,mergeable\,baseRefName\,state\,changedFiles\,headRefName -q \[.headRefOid\,\ .mergeable\,\ .baseRefName\,\ .state\,\ \(.changedFiles\ \|\ tostring\)\,\ .headRefName\]\ \|\ join\(\"\ \"\)
+gh api graphql -f o=o -f r=r -F n=7 -f h=4444444444444444444444444444444444444444 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
+gh api --paginate repos/o/r/commits/4444444444444444444444444444444444444444/check-runs\?per_page=100 -i
+gh api --paginate repos/o/r/commits/4444444444444444444444444444444444444444/status\?per_page=100 -i
+gh api repos/o/r/commits/refs/pull/7/merge -i
+gh api repos/o/r/contents/.github/workflows\?ref=4444444444444444444444444444444444444444 -i
+gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml\?ref=4444444444444444444444444444444444444444 -i
+gh api --paginate repos/o/r/actions/workflows\?per_page=100 -i
+gh api repos/o/r/compare/main...4444444444444444444444444444444444444444 -i
+gh pr view 7 --repo o/r --json state\,headRefOid
```

## merge_base_tell_fails calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api graphql -f o=o -f r=r -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}

```diff
-gh api graphql -f o=o -f r=r -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
-gh pr view 7 --repo o/r --json headRefOid\,mergeable\,baseRefName\,state\,changedFiles\,headRefName -q \[.headRefOid\,\ .mergeable\,\ .baseRefName\,\ .state\,\ \(.changedFiles\ \|\ tostring\)\,\ .headRefName\]\ \|\ join\(\"\ \"\)
-gh api graphql -f o=o -f r=r -F n=7 -f h=4bcf0e0d0fd173b23ed0c6adb9f8095851a749af -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
-gh api --paginate repos/o/r/commits/4bcf0e0d0fd173b23ed0c6adb9f8095851a749af/check-runs\?per_page=100 -i
-gh api --paginate repos/o/r/commits/4bcf0e0d0fd173b23ed0c6adb9f8095851a749af/status\?per_page=100 -i
```

## merge_base_tell_fails calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json state\,headRefOid

```diff
-gh pr view 7 --repo o/r --json state\,headRefOid
```

## merge_base_tell_fails calls:fg

```diff
 gh api repos/o/r/compare/eed13c1a776e056576bbbe2d7f0b8d82e72736f7...8d5c02e030f2b90d449eae658c4e4487c5c28891
+gh api graphql -f o=o -f r=r -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
+gh pr view 7 --repo o/r --json headRefOid\,mergeable\,baseRefName\,state\,changedFiles\,headRefName -q \[.headRefOid\,\ .mergeable\,\ .baseRefName\,\ .state\,\ \(.changedFiles\ \|\ tostring\)\,\ .headRefName\]\ \|\ join\(\"\ \"\)
+gh api graphql -f o=o -f r=r -F n=7 -f h=4bcf0e0d0fd173b23ed0c6adb9f8095851a749af -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
+gh api --paginate repos/o/r/commits/4bcf0e0d0fd173b23ed0c6adb9f8095851a749af/check-runs\?per_page=100 -i
+gh api --paginate repos/o/r/commits/4bcf0e0d0fd173b23ed0c6adb9f8095851a749af/status\?per_page=100 -i
+gh pr view 7 --repo o/r --json state\,headRefOid
```

## merge_elsewhere calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api graphql -f o=o -f r=r -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}

```diff
-gh api graphql -f o=o -f r=r -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
-gh pr view 7 --repo o/r --json headRefOid\,mergeable\,baseRefName\,state\,changedFiles\,headRefName -q \[.headRefOid\,\ .mergeable\,\ .baseRefName\,\ .state\,\ \(.changedFiles\ \|\ tostring\)\,\ .headRefName\]\ \|\ join\(\"\ \"\)
-gh api graphql -f o=o -f r=r -F n=7 -f h=3333333333333333333333333333333333333333 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
-gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/check-runs\?per_page=100 -i
-gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100 -i
-gh api repos/o/r/commits/refs/pull/7/merge -i
-gh api repos/o/r/contents/.github/workflows\?ref=3333333333333333333333333333333333333333 -i
-gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml\?ref=3333333333333333333333333333333333333333 -i
-gh api --paginate repos/o/r/actions/workflows\?per_page=100 -i
-gh api repos/o/r/compare/main...3333333333333333333333333333333333333333 -i
```

## merge_elsewhere calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json state\,headRefOid

```diff
-gh pr view 7 --repo o/r --json state\,headRefOid
```

## merge_elsewhere calls:fg

```diff
 gh api repos/o/r/compare/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb...1111111111111111111111111111111111111111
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
+gh pr view 7 --repo o/r --json state\,headRefOid
```

## merge_union_pull_first calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api graphql -f o=o -f r=r -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}

```diff
-gh api graphql -f o=o -f r=r -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
-gh pr view 7 --repo o/r --json headRefOid\,mergeable\,baseRefName\,state\,changedFiles\,headRefName -q \[.headRefOid\,\ .mergeable\,\ .baseRefName\,\ .state\,\ \(.changedFiles\ \|\ tostring\)\,\ .headRefName\]\ \|\ join\(\"\ \"\)
-gh api graphql -f o=o -f r=r -F n=7 -f h=134852b0d3d60f8a1ae2ed700b3f155add7748ce -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
-gh api --paginate repos/o/r/commits/134852b0d3d60f8a1ae2ed700b3f155add7748ce/check-runs\?per_page=100 -i
-gh api --paginate repos/o/r/commits/134852b0d3d60f8a1ae2ed700b3f155add7748ce/status\?per_page=100 -i
-gh api repos/o/r/commits/refs/pull/7/merge -i
-gh api repos/o/r/contents/.github/workflows\?ref=134852b0d3d60f8a1ae2ed700b3f155add7748ce -i
```

## merge_union_pull_first calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json state\,headRefOid

```diff
-gh pr view 7 --repo o/r --json state\,headRefOid
```

## merge_union_pull_first calls:fg

```diff
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
+gh api graphql -f o=o -f r=r -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
+gh pr view 7 --repo o/r --json headRefOid\,mergeable\,baseRefName\,state\,changedFiles\,headRefName -q \[.headRefOid\,\ .mergeable\,\ .baseRefName\,\ .state\,\ \(.changedFiles\ \|\ tostring\)\,\ .headRefName\]\ \|\ join\(\"\ \"\)
+gh api graphql -f o=o -f r=r -F n=7 -f h=134852b0d3d60f8a1ae2ed700b3f155add7748ce -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
+gh api --paginate repos/o/r/commits/134852b0d3d60f8a1ae2ed700b3f155add7748ce/check-runs\?per_page=100 -i
+gh api --paginate repos/o/r/commits/134852b0d3d60f8a1ae2ed700b3f155add7748ce/status\?per_page=100 -i
+gh api repos/o/r/commits/refs/pull/7/merge -i
+gh api repos/o/r/contents/.github/workflows\?ref=134852b0d3d60f8a1ae2ed700b3f155add7748ce -i
+gh pr view 7 --repo o/r --json state\,headRefOid
```

## merge_union_resolved calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api graphql -f o=o -f r=r -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}

```diff
-gh api graphql -f o=o -f r=r -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
-gh pr view 7 --repo o/r --json headRefOid\,mergeable\,baseRefName\,state\,changedFiles\,headRefName -q \[.headRefOid\,\ .mergeable\,\ .baseRefName\,\ .state\,\ \(.changedFiles\ \|\ tostring\)\,\ .headRefName\]\ \|\ join\(\"\ \"\)
-gh api graphql -f o=o -f r=r -F n=7 -f h=f001e7539c3b18530ede9104230d8ac7ac50bc1c -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
-gh api --paginate repos/o/r/commits/f001e7539c3b18530ede9104230d8ac7ac50bc1c/check-runs\?per_page=100 -i
-gh api --paginate repos/o/r/commits/f001e7539c3b18530ede9104230d8ac7ac50bc1c/status\?per_page=100 -i
-gh api repos/o/r/commits/refs/pull/7/merge -i
-gh api repos/o/r/contents/.github/workflows\?ref=f001e7539c3b18530ede9104230d8ac7ac50bc1c -i
```

## merge_union_resolved calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json state\,headRefOid

```diff
-gh pr view 7 --repo o/r --json state\,headRefOid
```

## merge_union_resolved calls:fg

```diff
 gh api -X PUT -f expected_head_sha=a80ceae5c43c69d5a05113b4da391a5281e936dd repos/o/r/pulls/7/update-branch
+gh api graphql -f o=o -f r=r -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
+gh pr view 7 --repo o/r --json headRefOid\,mergeable\,baseRefName\,state\,changedFiles\,headRefName -q \[.headRefOid\,\ .mergeable\,\ .baseRefName\,\ .state\,\ \(.changedFiles\ \|\ tostring\)\,\ .headRefName\]\ \|\ join\(\"\ \"\)
+gh api graphql -f o=o -f r=r -F n=7 -f h=f001e7539c3b18530ede9104230d8ac7ac50bc1c -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
+gh api --paginate repos/o/r/commits/f001e7539c3b18530ede9104230d8ac7ac50bc1c/check-runs\?per_page=100 -i
+gh api --paginate repos/o/r/commits/f001e7539c3b18530ede9104230d8ac7ac50bc1c/status\?per_page=100 -i
+gh api repos/o/r/commits/refs/pull/7/merge -i
+gh api repos/o/r/contents/.github/workflows\?ref=f001e7539c3b18530ede9104230d8ac7ac50bc1c -i
```

```diff
 gh repo view <root>/origin.git --json nameWithOwner
+gh pr view 7 --repo o/r --json state\,headRefOid
```

## merge_elsewhere_reconcile_fail calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api graphql -f o=o -f r=r -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}

```diff
-gh api graphql -f o=o -f r=r -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
-gh pr view 7 --repo o/r --json headRefOid\,mergeable\,baseRefName\,state\,changedFiles\,headRefName -q \[.headRefOid\,\ .mergeable\,\ .baseRefName\,\ .state\,\ \(.changedFiles\ \|\ tostring\)\,\ .headRefName\]\ \|\ join\(\"\ \"\)
-gh api graphql -f o=o -f r=r -F n=7 -f h=3333333333333333333333333333333333333333 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
-gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/check-runs\?per_page=100 -i
-gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100 -i
-gh api repos/o/r/commits/refs/pull/7/merge -i
-gh api repos/o/r/contents/.github/workflows\?ref=3333333333333333333333333333333333333333 -i
-gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml\?ref=3333333333333333333333333333333333333333 -i
-gh api --paginate repos/o/r/actions/workflows\?per_page=100 -i
-gh api repos/o/r/compare/main...3333333333333333333333333333333333333333 -i
```

## merge_elsewhere_reconcile_fail calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json state\,headRefOid

```diff
-gh pr view 7 --repo o/r --json state\,headRefOid
```

## merge_elsewhere_reconcile_fail calls:fg

```diff
 gh api repos/o/r/compare/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb...1111111111111111111111111111111111111111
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
+gh pr view 7 --repo o/r --json state\,headRefOid
```

## merge_admin_recheck calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh api graphql -f o=o -f r=r -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}

```diff
-gh api graphql -f o=o -f r=r -F n=7 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits\(last:\ 1\)\ \{\ nodes\ \{\ commit\ \{\ ...C\ \}\ \}\ \}\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
-gh pr view 7 --repo o/r --json headRefOid\,mergeable\,baseRefName\,state\,changedFiles\,headRefName -q \[.headRefOid\,\ .mergeable\,\ .baseRefName\,\ .state\,\ \(.changedFiles\ \|\ tostring\)\,\ .headRefName\]\ \|\ join\(\"\ \"\)
-gh api graphql -f o=o -f r=r -F n=7 -f h=3333333333333333333333333333333333333333 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
-gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/check-runs\?per_page=100 -i
-gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100 -i
-gh api repos/o/r/commits/refs/pull/7/merge -i
-gh api repos/o/r/contents/.github/workflows\?ref=3333333333333333333333333333333333333333 -i
-gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml\?ref=3333333333333333333333333333333333333333 -i
-gh api --paginate repos/o/r/actions/workflows\?per_page=100 -i
-gh api repos/o/r/compare/main...3333333333333333333333333333333333333333 -i
```

## merge_admin_recheck calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json state\,headRefOid

```diff
-gh pr view 7 --repo o/r --json state\,headRefOid
```

## merge_admin_recheck calls:fg

```diff
 gh api repos/o/r/compare/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb...1111111111111111111111111111111111111111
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
+gh pr view 7 --repo o/r --json state\,headRefOid
```
