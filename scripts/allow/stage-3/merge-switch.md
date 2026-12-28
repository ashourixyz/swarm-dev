---
story: merge-switch
kind: stage
---

# swarm.sh merge runs in Go, so two of its PR reads move onto the foreground

merge's Go (cmd/swarm/merge.go) makes the calls bash's merge_pr made, in the same order, with one difference in where two of them run.
Bash read the PR through a pipeline into its json helper, `gh pr view ... | json ...`: the front's read (`--json state,headRefOid,baseRefName,changedFiles,headRefName`) and merged_state's reads back after `gh pr merge` (`--json state,mergeCommit`).
The gh in such a pipeline is not the youngest child its shell waits on, so the run gives it a background step of its own, labelled by the gh shim.
The Go starts gh and waits on it, so the same calls are on the foreground, in their place.
Each hunk below takes a call out of the shim's step and puts it on `calls:fg`; no call is added or dropped, and stdout, stderr, the exit and the files are as before.
The close_start_merge and close_start_no_dir_conductor fixtures (tests/diff_fixtures_close_idle_start.sh, added after this story merged) make the same two moved reads, so the tag run against a tag before this story covers them here.

## close_start_merge calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## close_start_merge calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,mergeCommit] gh pr view 7 --repo o/r --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo o/r --json state\,mergeCommit
```

## close_start_merge calls:fg

```diff
 herdr agent list
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/o/r/pulls/7/files\?per_page=100
 gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
```

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
 gh pr merge 7 --repo o/r --squash --match-head-commit 1111111111111111111111111111111111111111
+gh pr view 7 --repo o/r --json state\,mergeCommit
 gh api --paginate repos/o/r/rules/branches/main\?per_page=100
 gh api repos/o/r/branches/main/protection
 gh api repos/o/r/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## close_start_no_dir_conductor calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## close_start_no_dir_conductor calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,mergeCommit] gh pr view 7 --repo o/r --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo o/r --json state\,mergeCommit
```

## close_start_no_dir_conductor calls:fg

```diff
 herdr agent list
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/o/r/pulls/7/files\?per_page=100
 gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
```

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
 gh pr merge 7 --repo o/r --squash --match-head-commit 1111111111111111111111111111111111111111
+gh pr view 7 --repo o/r --json state\,mergeCommit
 gh api --paginate repos/o/r/rules/branches/main\?per_page=100
 gh api repos/o/r/branches/main/protection
 gh api repos/o/r/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## dropped_merge_head_clean calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## dropped_merge_head_clean calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,mergeCommit] gh pr view 7 --repo o/r --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo o/r --json state\,mergeCommit
```

## dropped_merge_head_clean calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=1d360f8b43a3ba13d12912f0b63c87704708d90b -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/1d360f8b43a3ba13d12912f0b63c87704708d90b/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/1d360f8b43a3ba13d12912f0b63c87704708d90b/status\?per_page=100
```

```diff
 gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status\?per_page=100
 gh pr merge 7 --repo o/r --squash --match-head-commit 1d360f8b43a3ba13d12912f0b63c87704708d90b
+gh pr view 7 --repo o/r --json state\,mergeCommit
 gh api --paginate repos/o/r/rules/branches/main\?per_page=100
 gh api repos/o/r/branches/main/protection
 gh api repos/o/r/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## dropped_merge_held_record calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## dropped_merge_held_record calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=9841ad41316991768cd9dde70e604c12eeea4b87 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/9841ad41316991768cd9dde70e604c12eeea4b87/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/9841ad41316991768cd9dde70e604c12eeea4b87/status\?per_page=100
```

## dropped_merge_max_commits calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## dropped_merge_max_commits calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=ef3318880c33c1f48f7474ecd2479bed419ad0ec -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/ef3318880c33c1f48f7474ecd2479bed419ad0ec/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/ef3318880c33c1f48f7474ecd2479bed419ad0ec/status\?per_page=100
```

## dropped_merge_unchecked calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## dropped_merge_unchecked calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=dfc3e110a3c1be91cdc5225f471cd48332ae967e -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/dfc3e110a3c1be91cdc5225f471cd48332ae967e/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/dfc3e110a3c1be91cdc5225f471cd48332ae967e/status\?per_page=100
```

## epic_guard_merge_stage calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## epic_guard_merge_stage calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/o/r/pulls/7/files\?per_page=100
 gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
```

## gate_release_bot_bin calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## gate_release_bot_bin calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=b4da9feaef8468394c8a16265ac48c8446e83880
```

## gate_release_fix_main_docs calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## gate_release_fix_main_docs calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=d6431834e3c8cc56e7cabf34a0034216685fb4a4
```

## gate_release_gh_fails calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## gate_release_gh_fails calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=7218445a02151a8babef6f2c453e7b96e4ae0973
```

## gate_release_renovate calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## gate_release_renovate calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=7cffe48d97c4076cadd648ede295fa8a3af15c39
```

## go_paths_release calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## go_paths_release calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

## merge_base_compare_fails calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_base_compare_fails calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

## merge_base_pulled calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_base_pulled calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,mergeCommit] gh pr view 7 --repo o/r --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo o/r --json state\,mergeCommit
```

## merge_base_pulled calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=8d5c02e030f2b90d449eae658c4e4487c5c28891 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/8d5c02e030f2b90d449eae658c4e4487c5c28891/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/8d5c02e030f2b90d449eae658c4e4487c5c28891/status\?per_page=100
```

```diff
 gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status\?per_page=100
 gh pr merge 7 --repo o/r --squash --match-head-commit 4bcf0e0d0fd173b23ed0c6adb9f8095851a749af
+gh pr view 7 --repo o/r --json state\,mergeCommit
 gh api --paginate repos/o/r/rules/branches/main\?per_page=100
 gh api repos/o/r/branches/main/protection
 gh api repos/o/r/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## merge_base_tell_fails calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_base_tell_fails calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=8d5c02e030f2b90d449eae658c4e4487c5c28891 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/8d5c02e030f2b90d449eae658c4e4487c5c28891/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/8d5c02e030f2b90d449eae658c4e4487c5c28891/status\?per_page=100
```

## merge_board_flaky calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_board_flaky calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,mergeCommit] gh pr view 7 --repo o/r --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo o/r --json state\,mergeCommit
```

## merge_board_flaky calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/o/r/pulls/7/files\?per_page=100
 gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
```

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
 gh pr merge 7 --repo o/r --squash --match-head-commit 1111111111111111111111111111111111111111
+gh pr view 7 --repo o/r --json state\,mergeCommit
 gh api --paginate repos/o/r/rules/branches/main\?per_page=100
 gh api repos/o/r/branches/main/protection
 gh api repos/o/r/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## merge_direct calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_direct calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,mergeCommit] gh pr view 7 --repo o/r --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo o/r --json state\,mergeCommit
```

## merge_direct calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

```diff
 gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status\?per_page=100
 gh pr merge 7 --repo o/r --squash --match-head-commit 1111111111111111111111111111111111111111
+gh pr view 7 --repo o/r --json state\,mergeCommit
 gh api --paginate repos/o/r/rules/branches/main\?per_page=100
 gh api repos/o/r/branches/main/protection
 gh api repos/o/r/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## merge_grant_refused calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_grant_refused calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

## merge_not_review calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_not_review calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_readers_grant_moved calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_readers_grant_moved calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

## merge_readers_protected_case calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_readers_protected_case calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

## merge_readers_release_head_500 calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_readers_release_head_500 calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

## merge_release_queue calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_release_queue calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

## merge_union_resolved calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_union_resolved calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,mergeCommit] gh pr view 7 --repo o/r --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo o/r --json state\,mergeCommit
```

## merge_union_resolved calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=a80ceae5c43c69d5a05113b4da391a5281e936dd -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/a80ceae5c43c69d5a05113b4da391a5281e936dd/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/a80ceae5c43c69d5a05113b4da391a5281e936dd/status\?per_page=100
```

```diff
 gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status\?per_page=100
 gh pr merge 7 --repo o/r --squash --match-head-commit f001e7539c3b18530ede9104230d8ac7ac50bc1c
+gh pr view 7 --repo o/r --json state\,mergeCommit
 gh api --paginate repos/o/r/rules/branches/main\?per_page=100
 gh api repos/o/r/branches/main/protection
 gh api repos/o/r/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## reader_plugin_merge_none calls:[bash <root>/plugin/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## reader_plugin_merge_none calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

## release_check_list calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_check_list calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

## release_check_null calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_check_null calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

## release_check_two_parts calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_check_two_parts calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

## release_confirm_later_tag calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_confirm_later_tag calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,mergeCommit] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
```

## release_confirm_later_tag calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
 gh pr merge 7 --repo ashourixyz/swarm-dev --squash --match-head-commit 1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
 gh api --paginate repos/ashourixyz/swarm-dev/rules/branches/main\?per_page=100
 gh api repos/ashourixyz/swarm-dev/branches/main/protection
 gh api repos/ashourixyz/swarm-dev/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_confirm_pre_ahead calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_confirm_pre_ahead calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,mergeCommit] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
```

## release_confirm_pre_ahead calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
 gh pr merge 7 --repo ashourixyz/swarm-dev --squash --match-head-commit 1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
 gh api --paginate repos/ashourixyz/swarm-dev/rules/branches/main\?per_page=100
 gh api repos/ashourixyz/swarm-dev/branches/main/protection
 gh api repos/ashourixyz/swarm-dev/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_docs_board calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_docs_board calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=d09639a957384d595165cf6903e0b16baef66d62
```

## release_docs_foreign calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_docs_foreign calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/o/r/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.claude-plugin/plugin.json\?ref=b0b88e0e8c44590daa5ac21f4f0e7e34e337f81d
```

## release_docs_line_fence calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_docs_line_fence calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=04350d4db256bd4c0ecbdf393a271906bcb49802
```

## release_docs_line_quote calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_docs_line_quote calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=04350d4db256bd4c0ecbdf393a271906bcb49802
```

## release_docs_no_tag_line calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_docs_no_tag_line calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=04350d4db256bd4c0ecbdf393a271906bcb49802
```

## release_grant_epic_gone calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_grant_epic_gone calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=b9c09f12aaf60a0ea0f6cc2af4c01710ac9c0258
```

## release_grant_no_hld calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_grant_no_hld calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=8156a53d7e0825379fd1d0d380e96ad4986b9d83
```

## release_moved calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_moved calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

## release_parent_unread_log calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_parent_unread_log calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,mergeCommit] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
```

## release_parent_unread_log calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
 gh pr merge 7 --repo ashourixyz/swarm-dev --squash --match-head-commit 1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
 gh api --paginate repos/ashourixyz/swarm-dev/rules/branches/main\?per_page=100
 gh api repos/ashourixyz/swarm-dev/branches/main/protection
 gh api repos/ashourixyz/swarm-dev/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_queue_read_fails calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_queue_read_fails calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

## release_tag_off_base calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_tag_off_base calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

## release_upgrade_list_fails calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_upgrade_list_fails calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,mergeCommit] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
```

## release_upgrade_list_fails calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
 gh pr merge 7 --repo ashourixyz/swarm-dev --squash --match-head-commit 1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
 gh api --paginate repos/ashourixyz/swarm-dev/rules/branches/main\?per_page=100
 gh api repos/ashourixyz/swarm-dev/branches/main/protection
 gh api repos/ashourixyz/swarm-dev/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_upgrade_no_install calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_upgrade_no_install calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,mergeCommit] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
```

## release_upgrade_no_install calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
 gh pr merge 7 --repo ashourixyz/swarm-dev --squash --match-head-commit 1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
 gh api --paginate repos/ashourixyz/swarm-dev/rules/branches/main\?per_page=100
 gh api repos/ashourixyz/swarm-dev/branches/main/protection
 gh api repos/ashourixyz/swarm-dev/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## retro_release_covers_late calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## retro_release_covers_late calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=8844efdf4fef8aab0e1cd4394532846ca967684a
```

## costs_diff_fails calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## costs_diff_fails calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/o/r/pulls/7/files\?per_page=100
 gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
```

## dropped_merge_head_own calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## dropped_merge_head_own calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## dropped_merge_list_moved calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## dropped_merge_list_moved calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,mergeCommit] gh pr view 7 --repo o/r --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo o/r --json state\,mergeCommit
```

## dropped_merge_list_moved calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,mergeCommit] gh pr view 7 --repo o/r --json state\,mergeCommit #2

```diff
^
-gh pr view 7 --repo o/r --json state\,mergeCommit
```

## dropped_merge_list_moved calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,mergeCommit] gh pr view 7 --repo o/r --json state\,mergeCommit #3

```diff
^
-gh pr view 7 --repo o/r --json state\,mergeCommit
```

## dropped_merge_list_moved calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,mergeCommit] gh pr view 7 --repo o/r --json state\,mergeCommit #4

```diff
^
-gh pr view 7 --repo o/r --json state\,mergeCommit
```

## dropped_merge_list_moved calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,mergeCommit] gh pr view 7 --repo o/r --json state\,mergeCommit #5

```diff
^
-gh pr view 7 --repo o/r --json state\,mergeCommit
```

## dropped_merge_list_moved calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=372e272368b2a761155a1d46a189547780e19693 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/372e272368b2a761155a1d46a189547780e19693/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/372e272368b2a761155a1d46a189547780e19693/status\?per_page=100
```

```diff
 gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status\?per_page=100
 gh pr merge 7 --repo o/r --squash --match-head-commit 372e272368b2a761155a1d46a189547780e19693
+gh pr view 7 --repo o/r --json state\,mergeCommit
+gh pr view 7 --repo o/r --json state\,mergeCommit
+gh pr view 7 --repo o/r --json state\,mergeCommit
+gh pr view 7 --repo o/r --json state\,mergeCommit
+gh pr view 7 --repo o/r --json state\,mergeCommit
```

## dropped_merge_moved_ref calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## dropped_merge_moved_ref calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=ef3318880c33c1f48f7474ecd2479bed419ad0ec -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/ef3318880c33c1f48f7474ecd2479bed419ad0ec/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/ef3318880c33c1f48f7474ecd2479bed419ad0ec/status\?per_page=100
```

## gate_release_cached_fresh calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## gate_release_cached_fresh calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=b36da143e0317e3354af006daf8565248fedca27
```

## gate_release_fix_main_long calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## gate_release_fix_main_long calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=d7ab30208b15a1795af0dd8d02773002f8433571
```

## gate_release_go_docs calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## gate_release_go_docs calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=87b29a11766dba7ba7c6050a5ba47b9586224851
```

## gate_release_user_dependabot calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## gate_release_user_dependabot calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=3259ab8c22632205d3eec62851778a56182bb79c
```

## go_paths_guard calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## go_paths_guard calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

## merge_admin_recheck calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_admin_recheck calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

## merge_base_head_moved calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_base_head_moved calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

## merge_base_red calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_base_red calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

## merge_base_unchecked calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_base_unchecked calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

## merge_board_reconcile_fail calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_board_reconcile_fail calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,mergeCommit] gh pr view 7 --repo o/r --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo o/r --json state\,mergeCommit
```

## merge_board_reconcile_fail calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/o/r/pulls/7/files\?per_page=100
 gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
```

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
 gh pr merge 7 --repo o/r --squash --match-head-commit 1111111111111111111111111111111111111111
+gh pr view 7 --repo o/r --json state\,mergeCommit
 gh api --paginate repos/o/r/rules/branches/main\?per_page=100
 gh api repos/o/r/branches/main/protection
 gh api repos/o/r/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## merge_elsewhere calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_elsewhere calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

## merge_lead calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_lead calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,mergeCommit] gh pr view 7 --repo o/r --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo o/r --json state\,mergeCommit
```

## merge_lead calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

```diff
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
 gh api repos/o/r/compare/1111111111111111111111111111111111111111...main
 gh pr merge 7 --repo o/r --squash --match-head-commit 1111111111111111111111111111111111111111
+gh pr view 7 --repo o/r --json state\,mergeCommit
 gh api --paginate repos/o/r/rules/branches/main\?per_page=100
 gh api repos/o/r/branches/main/protection
 gh api repos/o/r/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## merge_queue calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_queue calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

## merge_readers_norepo calls:[bash <root>/norepo/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_readers_norepo calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

## merge_readers_release_base_404 calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_readers_release_base_404 calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

## merge_readers_unprotected calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_readers_unprotected calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,mergeCommit] gh pr view 7 --repo o/r --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo o/r --json state\,mergeCommit
```

## merge_readers_unprotected calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

```diff
 gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status\?per_page=100
 gh pr merge 7 --repo o/r --squash --match-head-commit 1111111111111111111111111111111111111111
+gh pr view 7 --repo o/r --json state\,mergeCommit
 gh api --paginate repos/o/r/rules/branches/main\?per_page=100
 gh api repos/o/r/branches/main/protection
 gh api repos/o/r/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## merge_union_other_file calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_union_other_file calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=aca8ef535101a3d5b503eefc1349b70cb488ba6f -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/aca8ef535101a3d5b503eefc1349b70cb488ba6f/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/aca8ef535101a3d5b503eefc1349b70cb488ba6f/status\?per_page=100
```

## reader_plugin_merge_unreadable calls:[bash <root>/plugin/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## reader_plugin_merge_unreadable calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

## release_check_below calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_check_below calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

## release_check_more calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_check_more calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

## release_check_number calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_check_number calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

## release_confirm_ahead_off_base calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_confirm_ahead_off_base calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,mergeCommit] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
```

## release_confirm_ahead_off_base calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
 gh pr merge 7 --repo ashourixyz/swarm-dev --squash --match-head-commit 1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
 gh api --paginate repos/ashourixyz/swarm-dev/rules/branches/main\?per_page=100
 gh api repos/ashourixyz/swarm-dev/branches/main/protection
 gh api repos/ashourixyz/swarm-dev/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_confirm_no_tag calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_confirm_no_tag calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,mergeCommit] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
```

## release_confirm_no_tag calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
 gh pr merge 7 --repo ashourixyz/swarm-dev --squash --match-head-commit 1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
 gh api --paginate repos/ashourixyz/swarm-dev/rules/branches/main\?per_page=100
 gh api repos/ashourixyz/swarm-dev/branches/main/protection
 gh api repos/ashourixyz/swarm-dev/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_confirm_pre_behind calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_confirm_pre_behind calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,mergeCommit] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
```

## release_confirm_pre_behind calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
 gh pr merge 7 --repo ashourixyz/swarm-dev --squash --match-head-commit 1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
 gh api --paginate repos/ashourixyz/swarm-dev/rules/branches/main\?per_page=100
 gh api repos/ashourixyz/swarm-dev/branches/main/protection
 gh api repos/ashourixyz/swarm-dev/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_docs_commands calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_docs_commands calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=10b751bacef1b82924353eaaf897a7c2b7b27b84
```

## release_docs_line_crlf calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_docs_line_crlf calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=04350d4db256bd4c0ecbdf393a271906bcb49802
```

## release_docs_line_one_letter calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_docs_line_one_letter calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=04350d4db256bd4c0ecbdf393a271906bcb49802
```

## release_docs_line_star calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_docs_line_star calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=04350d4db256bd4c0ecbdf393a271906bcb49802
```

## release_grant_board_state calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_grant_board_state calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=7193c5cbd8045517aaeb87142f77e1395459497a
```

## release_grant_gh_fails calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_grant_gh_fails calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=7193c5cbd8045517aaeb87142f77e1395459497a
```

## release_grant_none calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_grant_none calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

## release_parent_no_fetch calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_parent_no_fetch calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,mergeCommit] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
```

## release_parent_no_fetch calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
 gh pr merge 7 --repo ashourixyz/swarm-dev --squash --match-head-commit 1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
 gh api --paginate repos/ashourixyz/swarm-dev/rules/branches/main\?per_page=100
 gh api repos/ashourixyz/swarm-dev/branches/main/protection
 gh api repos/ashourixyz/swarm-dev/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_queue_101 calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_queue_101 calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

## release_queue_warning calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_queue_warning calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

## release_upgrade_market_fails calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_upgrade_market_fails calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,mergeCommit] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
```

## release_upgrade_market_fails calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
 gh pr merge 7 --repo ashourixyz/swarm-dev --squash --match-head-commit 1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
 gh api --paginate repos/ashourixyz/swarm-dev/rules/branches/main\?per_page=100
 gh api repos/ashourixyz/swarm-dev/branches/main/protection
 gh api repos/ashourixyz/swarm-dev/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_upgrade_not_own calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_upgrade_not_own calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,mergeCommit] gh pr view 7 --repo o/r --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo o/r --json state\,mergeCommit
```

## release_upgrade_not_own calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/o/r/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
 gh pr merge 7 --repo o/r --squash --match-head-commit 1111111111111111111111111111111111111111
+gh pr view 7 --repo o/r --json state\,mergeCommit
 gh api --paginate repos/o/r/rules/branches/main\?per_page=100
 gh api repos/o/r/branches/main/protection
 gh api repos/o/r/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## retro_release_done calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## retro_release_done calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=180bde7be054d97b474b21fbd6a0caf7fa070062
```

## dropped_merge_head_space_clean calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## dropped_merge_head_space_clean calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,mergeCommit] gh pr view 7 --repo o/r --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo o/r --json state\,mergeCommit
```

## dropped_merge_head_space_clean calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=1d360f8b43a3ba13d12912f0b63c87704708d90b -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/1d360f8b43a3ba13d12912f0b63c87704708d90b/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/1d360f8b43a3ba13d12912f0b63c87704708d90b/status\?per_page=100
```

```diff
 gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status\?per_page=100
 gh pr merge 7 --repo o/r --squash --match-head-commit 1d360f8b43a3ba13d12912f0b63c87704708d90b
+gh pr view 7 --repo o/r --json state\,mergeCommit
 gh api --paginate repos/o/r/rules/branches/main\?per_page=100
 gh api repos/o/r/branches/main/protection
 gh api repos/o/r/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## dropped_merge_list_stale calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## dropped_merge_list_stale calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=372e272368b2a761155a1d46a189547780e19693 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/372e272368b2a761155a1d46a189547780e19693/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/372e272368b2a761155a1d46a189547780e19693/status\?per_page=100
```

## dropped_merge_no_merge calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## dropped_merge_no_merge calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,mergeCommit] gh pr view 7 --repo o/r --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo o/r --json state\,mergeCommit
```

## dropped_merge_no_merge calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=212b32e1c96c5c0d242ff53c6a6a40e255c94882 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/212b32e1c96c5c0d242ff53c6a6a40e255c94882/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/212b32e1c96c5c0d242ff53c6a6a40e255c94882/status\?per_page=100
```

```diff
 gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status\?per_page=100
 gh pr merge 7 --repo o/r --squash --match-head-commit 212b32e1c96c5c0d242ff53c6a6a40e255c94882
+gh pr view 7 --repo o/r --json state\,mergeCommit
 gh api --paginate repos/o/r/rules/branches/main\?per_page=100
 gh api repos/o/r/branches/main/protection
 gh api repos/o/r/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## gate_release_dependabot calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## gate_release_dependabot calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=252456aa92ad52e7d0c4bccd5ae7b3833e5ed6d3
```

## gate_release_fix_true calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## gate_release_fix_true calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=7218445a02151a8babef6f2c453e7b96e4ae0973
```

## gate_release_port_listed calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## gate_release_port_listed calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=833649a5d23def4a870eace63d3aded860a4c5e5
```

## go_paths_merge calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## go_paths_merge calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

## merge_base_board_other calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/other --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/other --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/other --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_base_board_other calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/other --json state,mergeCommit] gh pr view 7 --repo o/other --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo o/other --json state\,mergeCommit
```

## merge_base_board_other calls:fg

```diff
^
+gh pr view 7 --repo o/other --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=other -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/other/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
 gh api --paginate repos/o/other/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

```diff
 gh api --paginate repos/o/other/commits/7777777777777777777777777777777777777777/check-runs\?per_page=100
 gh api --paginate repos/o/other/commits/7777777777777777777777777777777777777777/status\?per_page=100
 gh pr merge 7 --repo o/other --squash --match-head-commit 3333333333333333333333333333333333333333
+gh pr view 7 --repo o/other --json state\,mergeCommit
 gh api --paginate repos/o/other/rules/branches/main\?per_page=100
 gh api repos/o/other/branches/main/protection
 gh api repos/o/other/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## merge_base_landed_admin calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_base_landed_admin calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

## merge_base_rounds calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_base_rounds calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

## merge_base_update_fails calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_base_update_fails calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

## merge_board_root calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_board_root calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/o/r/pulls/7/files\?per_page=100
```

## merge_elsewhere_reconcile_fail calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_elsewhere_reconcile_fail calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

## merge_lead_human calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_lead_human calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_queue_bad calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_queue_bad calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

## merge_readers_plugin_dir calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_readers_plugin_dir calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

## merge_readers_release_file calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_readers_release_file calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

## merge_reconcile_fail calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_reconcile_fail calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,mergeCommit] gh pr view 7 --repo o/r --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo o/r --json state\,mergeCommit
```

## merge_reconcile_fail calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

```diff
 gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status\?per_page=100
 gh pr merge 7 --repo o/r --squash --match-head-commit 1111111111111111111111111111111111111111
+gh pr view 7 --repo o/r --json state\,mergeCommit
 gh api --paginate repos/o/r/rules/branches/main\?per_page=100
 gh api repos/o/r/branches/main/protection
 gh api repos/o/r/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## merge_union_pull_first calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_union_pull_first calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=134852b0d3d60f8a1ae2ed700b3f155add7748ce -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/134852b0d3d60f8a1ae2ed700b3f155add7748ce/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/134852b0d3d60f8a1ae2ed700b3f155add7748ce/status\?per_page=100
```

## release_check_equal calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_check_equal calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

## release_check_nan calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_check_nan calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

## release_check_other_base calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_check_other_base calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
```

## release_confirm_draft calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_confirm_draft calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,mergeCommit] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
```

## release_confirm_draft calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
 gh pr merge 7 --repo ashourixyz/swarm-dev --squash --match-head-commit 1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
 gh api --paginate repos/ashourixyz/swarm-dev/rules/branches/main\?per_page=100
 gh api repos/ashourixyz/swarm-dev/branches/main/protection
 gh api repos/ashourixyz/swarm-dev/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_confirm_not_uploaded calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_confirm_not_uploaded calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,mergeCommit] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
```

## release_confirm_not_uploaded calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
 gh pr merge 7 --repo ashourixyz/swarm-dev --squash --match-head-commit 1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
 gh api --paginate repos/ashourixyz/swarm-dev/rules/branches/main\?per_page=100
 gh api repos/ashourixyz/swarm-dev/branches/main/protection
 gh api repos/ashourixyz/swarm-dev/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_confirm_pre_unread calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_confirm_pre_unread calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,mergeCommit] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
```

## release_confirm_pre_unread calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
 gh pr merge 7 --repo ashourixyz/swarm-dev --squash --match-head-commit 1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
 gh api --paginate repos/ashourixyz/swarm-dev/rules/branches/main\?per_page=100
 gh api repos/ashourixyz/swarm-dev/branches/main/protection
 gh api repos/ashourixyz/swarm-dev/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_docs_commands_sub calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_docs_commands_sub calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=eda6b239718c65d28fd5593af9f3edf4533854a2
```

## release_docs_line_dash calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_docs_line_dash calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=04350d4db256bd4c0ecbdf393a271906bcb49802
```

## release_docs_line_placeholder calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_docs_line_placeholder calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=04350d4db256bd4c0ecbdf393a271906bcb49802
```

## release_docs_no_repo calls:[bash <root>/plugin/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_docs_no_repo calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/o/r/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.claude-plugin/plugin.json\?ref=c6028c5f390808c9e2fe984c7804d1958c57ddde
```

## release_grant_branch_merge calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_grant_branch_merge calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=4520b5a80bfe8fcbbd789ee5bc154267ee5bc64f
```

## release_grant_granted calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_grant_granted calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=81e05737b052f0231c9b8f044f6b665b2ba374b7
```

## release_grant_outside calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_grant_outside calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=8156a53d7e0825379fd1d0d380e96ad4986b9d83
```

## release_parent_other calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_parent_other calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,mergeCommit] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
```

## release_parent_other calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
 gh pr merge 7 --repo ashourixyz/swarm-dev --squash --match-head-commit 1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
 gh api --paginate repos/ashourixyz/swarm-dev/rules/branches/main\?per_page=100
 gh api repos/ashourixyz/swarm-dev/branches/main/protection
 gh api repos/ashourixyz/swarm-dev/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_queue_no_entries calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_queue_no_entries calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

## release_tag_annotated calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_tag_annotated calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

## release_upgrade_ci_red calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_upgrade_ci_red calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,mergeCommit] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
```

## release_upgrade_ci_red calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
 gh pr merge 7 --repo ashourixyz/swarm-dev --squash --match-head-commit 1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
 gh api --paginate repos/ashourixyz/swarm-dev/rules/branches/main\?per_page=100
 gh api repos/ashourixyz/swarm-dev/branches/main/protection
 gh api repos/ashourixyz/swarm-dev/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_upgrade_moves calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_upgrade_moves calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,mergeCommit] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
```

## release_upgrade_moves calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
 gh pr merge 7 --repo ashourixyz/swarm-dev --squash --match-head-commit 1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
 gh api --paginate repos/ashourixyz/swarm-dev/rules/branches/main\?per_page=100
 gh api repos/ashourixyz/swarm-dev/branches/main/protection
 gh api repos/ashourixyz/swarm-dev/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_upgrade_not_run calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_upgrade_not_run calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,mergeCommit] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
```

## release_upgrade_not_run calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
 gh pr merge 7 --repo ashourixyz/swarm-dev --squash --match-head-commit 1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
 gh api --paginate repos/ashourixyz/swarm-dev/rules/branches/main\?per_page=100
 gh api repos/ashourixyz/swarm-dev/branches/main/protection
 gh api repos/ashourixyz/swarm-dev/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## retro_release_none calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## retro_release_none calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=e0cbb950b8a06a12609103f8876114cbad446e52
```

## costs_diff_board calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## costs_diff_board calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/o/r/pulls/7/files\?per_page=100
 gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
```

## dropped_merge_head_carried calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## dropped_merge_head_carried calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,mergeCommit] gh pr view 7 --repo o/r --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo o/r --json state\,mergeCommit
```

## dropped_merge_head_carried calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=f9ec6b876a6e3a7f217f4c1108073567bcf69e9f -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/f9ec6b876a6e3a7f217f4c1108073567bcf69e9f/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/f9ec6b876a6e3a7f217f4c1108073567bcf69e9f/status\?per_page=100
```

```diff
 gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status\?per_page=100
 gh pr merge 7 --repo o/r --squash --match-head-commit f9ec6b876a6e3a7f217f4c1108073567bcf69e9f
+gh pr view 7 --repo o/r --json state\,mergeCommit
 gh api --paginate repos/o/r/rules/branches/main\?per_page=100
 gh api repos/o/r/branches/main/protection
 gh api repos/o/r/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## dropped_merge_head_space_own calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## dropped_merge_head_space_own calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## dropped_merge_list_unread calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## dropped_merge_list_unread calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=372e272368b2a761155a1d46a189547780e19693 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/372e272368b2a761155a1d46a189547780e19693/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/372e272368b2a761155a1d46a189547780e19693/status\?per_page=100
```

## dropped_merge_own_story calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## dropped_merge_own_story calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,mergeCommit] gh pr view 7 --repo o/r --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo o/r --json state\,mergeCommit
```

## dropped_merge_own_story calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=ef3318880c33c1f48f7474ecd2479bed419ad0ec -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/ef3318880c33c1f48f7474ecd2479bed419ad0ec/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/ef3318880c33c1f48f7474ecd2479bed419ad0ec/status\?per_page=100
```

```diff
 gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status\?per_page=100
 gh pr merge 7 --repo o/r --squash --match-head-commit ef3318880c33c1f48f7474ecd2479bed419ad0ec
+gh pr view 7 --repo o/r --json state\,mergeCommit
 gh api --paginate repos/o/r/rules/branches/main\?per_page=100
 gh api repos/o/r/branches/main/protection
 gh api repos/o/r/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## gate_release_fix_main calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## gate_release_fix_main calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=172441f3c28f84017176522161f18a31ba67bb78
```

## gate_release_fix_x calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## gate_release_fix_x calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=fe9a638748928ae283cbe12b0ef25c4d3328f7e6
```

## gate_release_port_unlisted calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## gate_release_port_unlisted calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=abd5c1fabe59cc3866c1f52a51fbdcf8f6752ee2
```

## go_paths_agentenv calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## go_paths_agentenv calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

## go_paths_plugin calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## go_paths_plugin calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

## merge_base_board_own calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_base_board_own calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,mergeCommit] gh pr view 7 --repo o/r --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo o/r --json state\,mergeCommit
```

## merge_base_board_own calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

```diff
 gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status\?per_page=100
 gh pr merge 7 --repo o/r --squash --match-head-commit 1111111111111111111111111111111111111111
+gh pr view 7 --repo o/r --json state\,mergeCommit
 gh api --paginate repos/o/r/rules/branches/main\?per_page=100
 gh api repos/o/r/branches/main/protection
 gh api repos/o/r/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## merge_base_nudged calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_base_nudged calls:fg

```diff
^
 herdr agent list
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=8d5c02e030f2b90d449eae658c4e4487c5c28891 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/8d5c02e030f2b90d449eae658c4e4487c5c28891/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/8d5c02e030f2b90d449eae658c4e4487c5c28891/status\?per_page=100
```

## merge_base_second_round calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_base_second_round calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,mergeCommit] gh pr view 7 --repo o/r --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo o/r --json state\,mergeCommit
```

## merge_base_second_round calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

```diff
 gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status\?per_page=100
 gh pr merge 7 --repo o/r --squash --match-head-commit 4444444444444444444444444444444444444444
+gh pr view 7 --repo o/r --json state\,mergeCommit
 gh api --paginate repos/o/r/rules/branches/main\?per_page=100
 gh api repos/o/r/branches/main/protection
 gh api repos/o/r/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## merge_board calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_board calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,mergeCommit] gh pr view 7 --repo o/r --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo o/r --json state\,mergeCommit
```

## merge_board calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/o/r/pulls/7/files\?per_page=100
 gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
```

```diff
 gh pr view https://github.com/o/r/pull/7 --json state\,isDraft\,headRefOid
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
 gh pr merge 7 --repo o/r --squash --match-head-commit 1111111111111111111111111111111111111111
+gh pr view 7 --repo o/r --json state\,mergeCommit
 gh api --paginate repos/o/r/rules/branches/main\?per_page=100
 gh api repos/o/r/branches/main/protection
 gh api repos/o/r/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## merge_flaky calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_flaky calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,mergeCommit] gh pr view 7 --repo o/r --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo o/r --json state\,mergeCommit
```

## merge_flaky calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

```diff
 gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status\?per_page=100
 gh pr merge 7 --repo o/r --squash --match-head-commit 1111111111111111111111111111111111111111
+gh pr view 7 --repo o/r --json state\,mergeCommit
 gh api --paginate repos/o/r/rules/branches/main\?per_page=100
 gh api repos/o/r/branches/main/protection
 gh api repos/o/r/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## merge_money_hold calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_money_hold calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_readers_code calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_readers_code calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,mergeCommit] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
```

## merge_readers_code calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/commits/7777777777777777777777777777777777777777/check-runs\?per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/7777777777777777777777777777777777777777/status\?per_page=100
 gh pr merge 7 --repo ashourixyz/swarm-dev --squash --match-head-commit 1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
 gh api --paginate repos/ashourixyz/swarm-dev/rules/branches/main\?per_page=100
 gh api repos/ashourixyz/swarm-dev/branches/main/protection
 gh api repos/ashourixyz/swarm-dev/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## merge_readers_protected calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_readers_protected calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

## merge_readers_release_head_404 calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_readers_release_head_404 calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

## merge_red_main calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_red_main calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,mergeCommit] gh pr view 7 --repo o/r --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo o/r --json state\,mergeCommit
```

## merge_red_main calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

```diff
 gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/7777777777777777777777777777777777777777/status\?per_page=100
 gh pr merge 7 --repo o/r --squash --match-head-commit 1111111111111111111111111111111111111111
+gh pr view 7 --repo o/r --json state\,mergeCommit
 gh api --paginate repos/o/r/rules/branches/main\?per_page=100
 gh api repos/o/r/branches/main/protection
 gh api repos/o/r/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## merge_union_push_refused calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_union_push_refused calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=o -f r=r -F n=7 -f h=a80ceae5c43c69d5a05113b4da391a5281e936dd -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/o/r/commits/a80ceae5c43c69d5a05113b4da391a5281e936dd/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/a80ceae5c43c69d5a05113b4da391a5281e936dd/status\?per_page=100
```

## reader_plugin_merge calls:[bash <root>/plugin/bin/gh-shim/gh pr view 7 --repo acme/widgets --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo acme/widgets --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo acme/widgets --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## reader_plugin_merge calls:fg

```diff
^
+gh pr view 7 --repo acme/widgets --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh api graphql -f o=acme -f r=widgets -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
 gh api --paginate repos/acme/widgets/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
 gh api --paginate repos/acme/widgets/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

## release_check_key_order calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_check_key_order calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

## release_check_not_json calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_check_not_json calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

## release_check_true calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_check_true calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

## release_confirm_lacks_file calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_confirm_lacks_file calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,mergeCommit] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
```

## release_confirm_lacks_file calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
 gh pr merge 7 --repo ashourixyz/swarm-dev --squash --match-head-commit 1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
 gh api --paginate repos/ashourixyz/swarm-dev/rules/branches/main\?per_page=100
 gh api repos/ashourixyz/swarm-dev/branches/main/protection
 gh api repos/ashourixyz/swarm-dev/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_confirm_off_base calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_confirm_off_base calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,mergeCommit] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
```

## release_confirm_off_base calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
 gh pr merge 7 --repo ashourixyz/swarm-dev --squash --match-head-commit 1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
 gh api --paginate repos/ashourixyz/swarm-dev/rules/branches/main\?per_page=100
 gh api repos/ashourixyz/swarm-dev/branches/main/protection
 gh api repos/ashourixyz/swarm-dev/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_confirm_queue_later_tag calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_confirm_queue_later_tag calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

## release_docs_doc calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_docs_doc calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=26d07fe21be15d865f3718f9d7423093c0359344
```

## release_docs_line_e_acute calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_docs_line_e_acute calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=04350d4db256bd4c0ecbdf393a271906bcb49802
```

## release_docs_line_plain calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_docs_line_plain calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=04350d4db256bd4c0ecbdf393a271906bcb49802
```

## release_docs_no_tag calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_docs_no_tag calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=04350d4db256bd4c0ecbdf393a271906bcb49802
```

## release_grant_draft calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_grant_draft calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=19d93c759cdf092118d0da99cf8500b7aa5114ff
```

## release_grant_merge_commit calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_grant_merge_commit calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=91e2b3dff82b6ee748640e9999c56e90e9dc8d73
```

## release_grant_unreadable calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_grant_unreadable calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=00ebce2bdf153bc01638d8f9a3a700a5de241b39
```

## release_parent_unread_gh calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_parent_unread_gh calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,mergeCommit] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
```

## release_parent_unread_gh calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
 gh pr merge 7 --repo ashourixyz/swarm-dev --squash --match-head-commit 1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
 gh api --paginate repos/ashourixyz/swarm-dev/rules/branches/main\?per_page=100
 gh api repos/ashourixyz/swarm-dev/branches/main/protection
 gh api repos/ashourixyz/swarm-dev/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_queue_other calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_queue_other calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

## release_tag_none calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_tag_none calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

## release_upgrade_cut_short calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_upgrade_cut_short calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,mergeCommit] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
```

## release_upgrade_cut_short calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
 gh pr merge 7 --repo ashourixyz/swarm-dev --squash --match-head-commit 1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
 gh api --paginate repos/ashourixyz/swarm-dev/rules/branches/main\?per_page=100
 gh api repos/ashourixyz/swarm-dev/branches/main/protection
 gh api repos/ashourixyz/swarm-dev/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_upgrade_no_copy calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_upgrade_no_copy calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,mergeCommit] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
```

## release_upgrade_no_copy calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
 gh pr merge 7 --repo ashourixyz/swarm-dev --squash --match-head-commit 1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
 gh api --paginate repos/ashourixyz/swarm-dev/rules/branches/main\?per_page=100
 gh api repos/ashourixyz/swarm-dev/branches/main/protection
 gh api repos/ashourixyz/swarm-dev/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_upgrade_two_installs calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## release_upgrade_two_installs calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,mergeCommit] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
```

## release_upgrade_two_installs calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
```

```diff
 gh pr view https://github.com/ashourixyz/swarm-dev/pull/7 --json state\,isDraft\,headRefOid
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=ashourixyz -f name=swarm-dev -F number=7
 gh pr merge 7 --repo ashourixyz/swarm-dev --squash --match-head-commit 1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,mergeCommit
 gh api --paginate repos/ashourixyz/swarm-dev/rules/branches/main\?per_page=100
 gh api repos/ashourixyz/swarm-dev/branches/main/protection
 gh api repos/ashourixyz/swarm-dev/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## retro_release_note calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
^
-gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## retro_release_note calls:fg

```diff
^
+gh pr view 7 --repo ashourixyz/swarm-dev --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
 gh repo view <root>/origin.git --json nameWithOwner
 gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=79cd86b38f2194df4f9e59bedf1da7d745ca3fa4
```

## merge_grant_case calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_grant_case calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,mergeCommit] gh pr view 7 --repo o/r --json state\,mergeCommit

```diff
-gh pr view 7 --repo o/r --json state\,mergeCommit
```

## merge_grant_case calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

```diff
 gh pr merge 7 --repo o/r --squash --match-head-commit 1111111111111111111111111111111111111111
+gh pr view 7 --repo o/r --json state\,mergeCommit
```

## merge_red_base calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json state,headRefOid,baseRefName,changedFiles,headRefName] gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName

```diff
-gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```

## merge_red_base calls:fg

```diff
^
+gh pr view 7 --repo o/r --json state\,headRefOid\,baseRefName\,changedFiles\,headRefName
```
