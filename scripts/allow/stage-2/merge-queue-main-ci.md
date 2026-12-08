---
story: merge-queue-main-ci
pr: 1573
kind: fix
---

# A queued merge asks whether the queue's run stands for CI on main first

After a merge through the merge queue, merge now runs the binary's `_ci-gate queue-main` before `ci_gate main`.
fx_merge_queue's base requires no checks, so queue-main reads the base's rules and its classic protection, finds none required and answers full.
merge then waits for CI on main as before, with the same stdout, stderr and exit.
The differences are those two reads, in the foreground calls, the gh stub's log and read counts, and the gh shim's gh-calls.tsv.

## merge_queue file:<root>/fx/branch.n

```diff
-1
+2
```

## merge_queue file:<root>/fx/rules.n

```diff
-1
+2
```

## merge_queue file:<root>/gh.log

```diff
 api repos/o/r/branches/main/protection
+api --paginate repos/o/r/rules/branches/main?per_page=100
+api repos/o/r/branches/main/protection
```

## merge_queue file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api repos/o/r/branches/main/protection	rest	-	1
+<time>	-	swarm.sh merge	api repos/o/r/rules/branches/main	rest	paginate	0
+<time>	-	swarm.sh merge	api repos/o/r/branches/main/protection	rest	-	1
```

## merge_queue calls:fg

```diff
 gh api graphql -f o=o -f r=r -F n=7 -f $'query=query($o: String!, $r: String!, $n: Int!) { repository(owner: $o, name: $r) { pullRequest(number: $n) {\n  id state headRefOid isInMergeQueue autoMergeRequest { enabledAt } mergeCommit { oid } mergeQueueEntry { state headCommit { oid } }\n  timelineItems(last: 5, itemTypes: [REMOVED_FROM_MERGE_QUEUE_EVENT]) { nodes { ... on RemovedFromMergeQueueEvent { reason createdAt } } } } } }'
 gh api graphql -f o=o -f r=r -F n=7 -f $'query=query($o: String!, $r: String!, $n: Int!) { repository(owner: $o, name: $r) { pullRequest(number: $n) {\n  id state headRefOid isInMergeQueue autoMergeRequest { enabledAt } mergeCommit { oid } mergeQueueEntry { state headCommit { oid } }\n  timelineItems(last: 5, itemTypes: [REMOVED_FROM_MERGE_QUEUE_EVENT]) { nodes { ... on RemovedFromMergeQueueEvent { reason createdAt } } } } } }'
+gh api --paginate repos/o/r/rules/branches/main\?per_page=100
+gh api repos/o/r/branches/main/protection
```

