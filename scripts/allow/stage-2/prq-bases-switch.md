---
story: prq-bases-switch
kind: stage
---

# The heads pass's open-PR list moves from a bash pipeline to the binary

The story moves open_story_prs, lead_bases and lead_nwo to the binary's _open-story-prs, _lead-bases and _lead-nwo entries; their bash keeps each name as a wrapper.
What wait --lead prints, the files it leaves and the gh calls it makes, in their order, are the same on both trees.
On the base tree, open_story_prs ran its gh pr list as `within ... gh pr list ... | python3 ...` inside a `$( )`: `within` is a shell function, so the pipeline ran it in a subshell of its own, which the `$( )` subshell did not wait on at once, and the differential run placed that call in a background step, `[bash <tree>/bin/swarm.sh wait --lead 0]`.
Here the binary starts gh itself and waits on it, so the same call is on calls:fg, in the same place among the pass's other calls.
So each fixture whose heads pass lists open PRs loses that step and gains the call on calls:fg, once per heads pass.
The hunks are diff-run's own, from tests/diff_run.sh --base --draft in a Linux container built as CI's test-shard job is; a run on macOS gives the same ones.
The lead_noagent_*, lead_stuck_* and lead_queue_* fixtures came after this PR merged, so its own run never saw them, and their hunks were added once the stage run from v0.45.0 found the same move in each.
They come from tests/diff_run.sh --stage 2 --draft from v0.45.0 to v0.47.2.
They live here, not in an entry of their own, because review-open-threads-gate's hunks for five of these fixtures expect the call already on calls:fg, and an entry applies in the order its file was added.

## lead_prs_merge calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_merge calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_held_paths calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_held_paths calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_held_unreadable calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_held_unreadable calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_held_dropped calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_held_dropped calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_money calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_money calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_kept calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_kept calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_cached calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_cached calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_view_fails calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_view_fails calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository #2

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_view_fails calls:fg

```diff
 gh api repos/o/r/contents/.github/workflows\?ref=1111111111111111111111111111111111111111
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

```diff
 gh pr view 7 --repo o/r --json headRefOid\,state\,baseRefName\,changedFiles --jq \[.headRefOid\,\ .state\,\ .baseRefName\,\ \(.changedFiles\ \|\ tostring\)\]\ \|\ join\(\"\ \"\)
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_gate_fails calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_gate_fails calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository #2

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_gate_fails calls:fg

```diff
 gh api repos/o/r/contents/.github/workflows\?ref=1111111111111111111111111111111111111111
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

```diff
 gh api --paginate repos/o/r/commits/2222222222222222222222222222222222222222/check-runs\?per_page=100
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_merged calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_merged calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_conflict calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_conflict calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_unmerged calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_unmerged calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_unknown calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_unknown calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository #2

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_unknown calls:fg

```diff
^
 herdr agent list
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

```diff
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100
 herdr agent list
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_ps_fails calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_ps_fails calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository #2

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_ps_fails calls:fg

```diff
^
 herdr agent list
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

```diff
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100
 herdr agent list
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_list_fails calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_list_fails calls:[bash <tree>/bin/swarm.sh wait --lead 60000] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_list_fails calls:[bash <tree>/bin/swarm.sh wait --lead 60000] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository #2

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_list_fails calls:[bash <tree>/bin/swarm.sh wait --lead 60000] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository #3

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_list_fails calls:[bash <tree>/bin/swarm.sh wait --lead 60000] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository #4

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_list_fails calls:fg

```diff
^
 herdr agent list
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

```diff
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100
 herdr agent list
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

```diff
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100
 herdr agent list
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
 gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
 gh api graphql -f o=o -f r=r -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequests\(states:\ OPEN\,\ first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ number\ url\ headRefName\ isCrossRepository\ isInMergeQueue\ timelineItems\(last:\ 1\,\ itemTypes:\ \[ADDED_TO_MERGE_QUEUE_EVENT\,\ REMOVED_FROM_MERGE_QUEUE_EVENT\]\)\ \{\ nodes\ \{\ __typename\ ...\ on\ RemovedFromMergeQueueEvent\ \{\ createdAt\ reason\ \}\ \}\ \}\ \}\ \}\ \}\ \}
 gh api --jq .default_branch repos/o/r
 gh api --jq .sha repos/o/r/commits/main
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100
 herdr agent list
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

```diff
 gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
 gh api graphql -f o=o -f r=r -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequests\(states:\ OPEN\,\ first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ number\ url\ headRefName\ isCrossRepository\ isInMergeQueue\ timelineItems\(last:\ 1\,\ itemTypes:\ \[ADDED_TO_MERGE_QUEUE_EVENT\,\ REMOVED_FROM_MERGE_QUEUE_EVENT\]\)\ \{\ nodes\ \{\ __typename\ ...\ on\ RemovedFromMergeQueueEvent\ \{\ createdAt\ reason\ \}\ \}\ \}\ \}\ \}\ \}\ \}
 gh api --jq .sha repos/o/r/commits/main
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100
 herdr agent list
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

```diff
 gh api graphql -f o=o -f r=r -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequests\(states:\ OPEN\,\ first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ number\ url\ headRefName\ isCrossRepository\ isInMergeQueue\ timelineItems\(last:\ 1\,\ itemTypes:\ \[ADDED_TO_MERGE_QUEUE_EVENT\,\ REMOVED_FROM_MERGE_QUEUE_EVENT\]\)\ \{\ nodes\ \{\ __typename\ ...\ on\ RemovedFromMergeQueueEvent\ \{\ createdAt\ reason\ \}\ \}\ \}\ \}\ \}\ \}\ \}
 gh api --jq .sha repos/o/r/commits/main
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100
 herdr agent list
 gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
 gh api graphql -f o=o -f r=r -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequests\(states:\ OPEN\,\ first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ number\ url\ headRefName\ isCrossRepository\ isInMergeQueue\ timelineItems\(last:\ 1\,\ itemTypes:\ \[ADDED_TO_MERGE_QUEUE_EVENT\,\ REMOVED_FROM_MERGE_QUEUE_EVENT\]\)\ \{\ nodes\ \{\ __typename\ ...\ on\ RemovedFromMergeQueueEvent\ \{\ createdAt\ reason\ \}\ \}\ \}\ \}\ \}\ \}\ \}
 gh api --jq .sha repos/o/r/commits/main
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/check-runs\?per_page=100
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100
 herdr agent list
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_merge_event calls:[bash <tree>/bin/swarm.sh wait --lead 60000] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_merge_event calls:[bash <tree>/bin/swarm.sh wait --lead 60000] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository #2

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_merge_event calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

```diff
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100
 herdr agent list
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_poll calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_poll calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_main_red calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_main_red calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_stopped calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_prs_stopped calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## test_running_lead calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R trx-o/trx-r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R trx-o/trx-r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## test_running_lead calls:fg

```diff
 gh repo view https://github.com/trx-o/trx-r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R trx-o/trx-r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_noagent_event calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_noagent_event calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository #2

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_noagent_event calls:fg

```diff
^
 herdr agent list
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

```diff
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100
 herdr agent list
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_noagent_granted_after calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_noagent_granted_after calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_noagent_granted_before calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_noagent_granted_before calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_noagent_held_money calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_noagent_held_money calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_noagent_herdr_fails calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_noagent_herdr_fails calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_noagent_hold_only calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_noagent_hold_only calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_noagent_poll calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_noagent_poll calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_noagent_ps_fails calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_noagent_ps_fails calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_noagent_restart calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_noagent_restart calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_noagent_review_cutoff calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_noagent_review_cutoff calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_noagent_review_failed calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_noagent_review_failed calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_noagent_review_merge calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_noagent_review_merge calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_noagent_review_restart calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_noagent_review_restart calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_noagent_review_two calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_noagent_review_two calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_noagent_review_went calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_noagent_review_went calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_noagent_stepup_closed calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_noagent_stepup_closed calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_noagent_stepup_ended calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_noagent_stepup_ended calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_noagent_stepup_runs calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_noagent_stepup_runs calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_noagent_tell_pending calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_noagent_tell_pending calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_noagent_upgrade calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_noagent_upgrade calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_queue_held calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_queue_held calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_queue_main_red_pick calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_queue_main_red_pick calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_queue_plan_grace calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_queue_plan_grace calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_queue_ps_fails calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_queue_ps_fails calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_queue_unpushed calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_queue_unpushed calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_queue_unpushed_pushed calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_queue_unpushed_pushed calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository #2

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_queue_unpushed_pushed calls:fg

```diff
^
 herdr agent list
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

```diff
 herdr agent read w:u --source recent-unwrapped
 herdr agent list
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_queue_unsent_builder calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_queue_unsent_builder calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_queue_unsent_review calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_queue_unsent_review calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_stuck_bg calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_stuck_bg calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_stuck_claude_hangs calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_stuck_claude_hangs calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository #2

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_stuck_claude_hangs calls:fg

```diff
^
 herdr agent list
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

```diff
 herdr agent read w:b --source recent-unwrapped
 herdr agent list
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_stuck_conflict calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_stuck_conflict calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_stuck_findings calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_stuck_findings calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_stuck_findings_early calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_stuck_findings_early calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_stuck_list_fails calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_stuck_list_fails calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository #2

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_stuck_list_fails calls:fg

```diff
^
 herdr agent list
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

```diff
 herdr agent read w:b --source recent-unwrapped
 herdr agent list
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_stuck_passed calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_stuck_passed calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_stuck_reported_backlog calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_stuck_reported_backlog calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_stuck_reported_epic calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_stuck_reported_epic calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_stuck_reported_none calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_stuck_reported_none calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_stuck_restack calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_stuck_restack calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_stuck_restack_pushed calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_stuck_restack_pushed calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_stuck_sign_committed calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_stuck_sign_committed calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_stuck_sign_dirty calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_stuck_sign_dirty calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_stuck_sign_git_fails calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_stuck_sign_git_fails calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository #2

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_stuck_sign_git_fails calls:fg

```diff
^
 herdr agent list
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

```diff
 herdr agent read w:a --source recent-unwrapped
 herdr agent list
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_stuck_sign_sorted calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_stuck_sign_sorted calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_stuck_tell_old calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_stuck_tell_old calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_stuck_test_run calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_stuck_test_run calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_stuck_unknown calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_stuck_unknown calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository #2

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_stuck_unknown calls:fg

```diff
^
 herdr agent list
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

```diff
 herdr agent read w:b --source recent-unwrapped
 herdr agent list
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_stuck_working calls:[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository

```diff
-gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```

## lead_stuck_working calls:fg

```diff
 gh repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
```
