---
story: finish-open-prs
pr: 1788
kind: fix
---

# wait --lead's heads pass reads each repo's merge-queue events

The heads pass now makes one GraphQL read of each repo's open PRs and their last merge-queue event (queue_dropped_read), for the queue-dropped: line.
The fixture's stub gh fails that read, so the pass goes on as before.

## test_running_lead file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh wait	repo view	graphql	-	0
 <time>	-	swarm.sh wait	pr list	graphql	-	0
+<time>	-	swarm.sh wait	api graphql	graphql	-	1
 <time>	-	swarm.sh wait	api repos/trx-o/trx-r	rest	-	1
```

## test_running_lead calls:fg

```diff
 herdr agent list
 gh repo view https://github.com/trx-o/trx-r.git --json nameWithOwner -q .nameWithOwner
+gh api graphql -f o=trx-o -f r=trx-r -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequests\(states:\ OPEN\,\ first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ number\ url\ headRefName\ isCrossRepository\ isInMergeQueue\ timelineItems\(last:\ 1\,\ itemTypes:\ \[ADDED_TO_MERGE_QUEUE_EVENT\,\ REMOVED_FROM_MERGE_QUEUE_EVENT\]\)\ \{\ nodes\ \{\ __typename\ ...\ on\ RemovedFromMergeQueueEvent\ \{\ createdAt\ reason\ \}\ \}\ \}\ \}\ \}\ \}\ \}
 gh api --jq .default_branch repos/trx-o/trx-r
 herdr pane process-info --pane w:p1
 herdr agent read w:p1 --source recent-unwrapped
```
