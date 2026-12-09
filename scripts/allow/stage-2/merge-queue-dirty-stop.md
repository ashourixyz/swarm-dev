---
story: merge-queue-dirty-stop
kind: stage
---

# The merge queue's read of a PR also reads its mergeStateStatus

The queued wait's read of the PR (stop.go's queueQuery) now asks for `mergeStateStatus`, so the wait can stop a PR that conflicts with no queue entry.
In fx_merge_queue the read's text changes, in the gh stub's log and in the foreground calls.
The ci_gate case files record the new read, so the base's binary, which sends the old one, fails each case in queued.cases and stop.cases that reads the PR, and the head passes them all.

## merge_queue file:<root>/gh.log

```diff
 pr merge 7 --repo o/r --auto --match-head-commit 1111111111111111111111111111111111111111
 api graphql -f o=o -f r=r -F n=7 -f query=query($o: String!, $r: String!, $n: Int!) { repository(owner: $o, name: $r) { pullRequest(number: $n) {
-  id state headRefOid isInMergeQueue autoMergeRequest { enabledAt } mergeCommit { oid } mergeQueueEntry { state headCommit { oid } }
+  id state headRefOid isInMergeQueue autoMergeRequest { enabledAt } mergeCommit { oid } mergeStateStatus mergeQueueEntry { state headCommit { oid } }
```

```diff
-  id state headRefOid isInMergeQueue autoMergeRequest { enabledAt } mergeCommit { oid } mergeQueueEntry { state headCommit { oid } }
+  id state headRefOid isInMergeQueue autoMergeRequest { enabledAt } mergeCommit { oid } mergeStateStatus mergeQueueEntry { state headCommit { oid } }
```

## merge_queue calls:fg

```diff
 gh pr merge 7 --repo o/r --auto --match-head-commit 1111111111111111111111111111111111111111
-gh api graphql -f o=o -f r=r -F n=7 -f $'query=query($o: String!, $r: String!, $n: Int!) { repository(owner: $o, name: $r) { pullRequest(number: $n) {\n  id state headRefOid isInMergeQueue autoMergeRequest { enabledAt } mergeCommit { oid } mergeQueueEntry { state headCommit { oid } }\n  timelineItems(last: 5, itemTypes: [REMOVED_FROM_MERGE_QUEUE_EVENT]) { nodes { ... on RemovedFromMergeQueueEvent { reason createdAt } } } } } }'
-gh api graphql -f o=o -f r=r -F n=7 -f $'query=query($o: String!, $r: String!, $n: Int!) { repository(owner: $o, name: $r) { pullRequest(number: $n) {\n  id state headRefOid isInMergeQueue autoMergeRequest { enabledAt } mergeCommit { oid } mergeQueueEntry { state headCommit { oid } }\n  timelineItems(last: 5, itemTypes: [REMOVED_FROM_MERGE_QUEUE_EVENT]) { nodes { ... on RemovedFromMergeQueueEvent { reason createdAt } } } } } }'
+gh api graphql -f o=o -f r=r -F n=7 -f $'query=query($o: String!, $r: String!, $n: Int!) { repository(owner: $o, name: $r) { pullRequest(number: $n) {\n  id state headRefOid isInMergeQueue autoMergeRequest { enabledAt } mergeCommit { oid } mergeStateStatus mergeQueueEntry { state headCommit { oid } }\n  timelineItems(last: 5, itemTypes: [REMOVED_FROM_MERGE_QUEUE_EVENT]) { nodes { ... on RemovedFromMergeQueueEvent { reason createdAt } } } } } }'
+gh api graphql -f o=o -f r=r -F n=7 -f $'query=query($o: String!, $r: String!, $n: Int!) { repository(owner: $o, name: $r) { pullRequest(number: $n) {\n  id state headRefOid isInMergeQueue autoMergeRequest { enabledAt } mergeCommit { oid } mergeStateStatus mergeQueueEntry { state headCommit { oid } }\n  timelineItems(last: 5, itemTypes: [REMOVED_FROM_MERGE_QUEUE_EVENT]) { nodes { ... on RemovedFromMergeQueueEvent { reason createdAt } } } } } }'
 gh api repos/o/r/branches/main
```

## ci_gate_cases_2_body stdout

```diff
-     1c1,2
-     < merged 0123456789abcdef0123456789abcdef01234567
-     ---
-     > error gh api graphql -f o=o -f r=r -F n=12 -f query=query($o: String!, $r: String!, $n: Int!) { repository(owner: $o, name: $r) { pullRequest(number: $n) { id state headRefOid isInMergeQueue autoMergeRequest { enabledAt } mergeCommit { oid } mergeQueueEntry { state headCommit { oid } } timelineItems(last: 5, itemTypes: [REMOVED_FROM_MERGE_QUEUE_EVENT]) { nodes { ... on RemovedFromMergeQueueEvent { reason createdAt } } } } } }: gh stub: no answer recorded for: api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ } (3 reads in a row failed)
-     > its state is unknown: take it out of the merge queue and turn auto-merge off by hand
-     1c1
-     < 0
-     ---
-     > 3
-     1,3c1,3
-     < api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeStateStatus\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-     < api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeStateStatus\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-     < api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeStateStatus\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-     ---
-     > api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-     > api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-     > api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-FAIL binary tests/ci_gate_cases/queued.cases: merged: the wait goes on until GitHub names the merge commit (0): stdout, exit code, gh calls not as wanted (< want, > got)
-     1c1,2
-     < dequeued (FAILED_CHECKS): test (failure) https://github.com/o/r/actions/runs/1/job/2; auto-merge is off
-     ---
-     > error gh api graphql -f o=o -f r=r -F n=12 -f query=query($o: String!, $r: String!, $n: Int!) { repository(owner: $o, name: $r) { pullRequest(number: $n) { id state headRefOid isInMergeQueue autoMergeRequest { enabledAt } mergeCommit { oid } mergeQueueEntry { state headCommit { oid } } timelineItems(last: 5, itemTypes: [REMOVED_FROM_MERGE_QUEUE_EVENT]) { nodes { ... on RemovedFromMergeQueueEvent { reason createdAt } } } } } }: gh stub: no answer recorded for: api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ } (3 reads in a row failed)
-     > its state is unknown: take it out of the merge queue and turn auto-merge off by hand
-     1c1
-     < 1
-     ---
-     > 3
-     1,5c1,3
-     < api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeStateStatus\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-     < api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeStateStatus\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-     < api --paginate repos/o/r/commits/9876543210fedcba9876543210fedcba98765432/check-runs?per_page=100
-     < api --paginate repos/o/r/commits/9876543210fedcba9876543210fedcba98765432/status?per_page=100
-     < api graphql -f id=PR_kwDO12 -f query=mutation($id:\ ID!)\ {\ disablePullRequestAutoMerge(input:\ {pullRequestId:\ $id})\ {\ clientMutationId\ }\ }
-     ---
-     > api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-     > api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-     > api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-FAIL binary tests/ci_gate_cases/queued.cases: a removal since the enqueue is a dequeue: GitHub's reason, the merge group's red checks, and auto-merge off (1): stdout, exit code, gh calls not as wanted (< want, > got)
-     1c1,2
-     < closed while queued
-     ---
-     > error gh api graphql -f o=o -f r=r -F n=12 -f query=query($o: String!, $r: String!, $n: Int!) { repository(owner: $o, name: $r) { pullRequest(number: $n) { id state headRefOid isInMergeQueue autoMergeRequest { enabledAt } mergeCommit { oid } mergeQueueEntry { state headCommit { oid } } timelineItems(last: 5, itemTypes: [REMOVED_FROM_MERGE_QUEUE_EVENT]) { nodes { ... on RemovedFromMergeQueueEvent { reason createdAt } } } } } }: gh stub: no answer recorded for: api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ } (3 reads in a row failed)
-     > its state is unknown: take it out of the merge queue and turn auto-merge off by hand
-     1c1
-     < 1
-     ---
-     > 3
-     1c1,3
-     < api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeStateStatus\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-     ---
-     > api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-     > api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-     > api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-FAIL binary tests/ci_gate_cases/queued.cases: closed while it waits (1): stdout, exit code, gh calls not as wanted (< want, > got)
-     1,2c1,4
-     < timeout (waiting its turn in the merge queue)
-     < it is out of the merge queue
-     ---
-     > timeout (a read failed: gh api graphql -f o=o -f r=r -F n=12 -f query=query($o: String!, $r: String!, $n: Int!) { repository(owner: $o, name: $r) { pullRequest(number: $n) {
-     >   id state headRefOid isInMergeQueue autoMergeRequest { enabledAt } mergeCommit { oid } mergeQueueEntry { state headCommit { oid } }
-     >   timelineItems(last: 5, itemTypes: [REMOVED_FROM_MERGE_QUEUE_EVENT]) { nodes { ... on RemovedFromMergeQueueEvent { reason createdAt } } } } } }: gh stub: no answer recorded for: api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ })
-     > its state is unknown: take it out of the merge queue and turn auto-merge off by hand
-     1,2c1
-     < api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeStateStatus\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-     < api graphql -f id=PR_kwDO12 -f query=mutation($id:\ ID!)\ {\ dequeuePullRequest(input:\ {id:\ $id})\ {\ clientMutationId\ }\ }
-     ---
-     > api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-FAIL binary tests/ci_gate_cases/queued.cases: a deadline of 0 seconds ends the wait after one read, and the PR leaves the queue (2): stdout, gh calls not as wanted (< want, > got)
-     1,2c1,2
-     < error gh api graphql -f o=o -f r=r -F n=12 -f query=query($o: String!, $r: String!, $n: Int!) { repository(owner: $o, name: $r) { pullRequest(number: $n) { id state headRefOid isInMergeQueue autoMergeRequest { enabledAt } mergeCommit { oid } mergeStateStatus mergeQueueEntry { state headCommit { oid } } timelineItems(last: 5, itemTypes: [REMOVED_FROM_MERGE_QUEUE_EVENT]) { nodes { ... on RemovedFromMergeQueueEvent { reason createdAt } } } } } }: HTTP 502: Bad Gateway (https://api.github.com/graphql) (3 reads in a row failed)
-     < auto-merge is off and it is out of the merge queue
-     ---
-     > error gh api graphql -f o=o -f r=r -F n=12 -f query=query($o: String!, $r: String!, $n: Int!) { repository(owner: $o, name: $r) { pullRequest(number: $n) { id state headRefOid isInMergeQueue autoMergeRequest { enabledAt } mergeCommit { oid } mergeQueueEntry { state headCommit { oid } } timelineItems(last: 5, itemTypes: [REMOVED_FROM_MERGE_QUEUE_EVENT]) { nodes { ... on RemovedFromMergeQueueEvent { reason createdAt } } } } } }: gh stub: no answer recorded for: api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ } (3 reads in a row failed)
-     > its state is unknown: take it out of the merge queue and turn auto-merge off by hand
-     1,6c1,3
-     < api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeStateStatus\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-     < api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeStateStatus\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-     < api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeStateStatus\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-     < api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeStateStatus\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-     < api graphql -f id=PR_kwDO12 -f query=mutation($id:\ ID!)\ {\ disablePullRequestAutoMerge(input:\ {pullRequestId:\ $id})\ {\ clientMutationId\ }\ }
-     < api graphql -f id=PR_kwDO12 -f query=mutation($id:\ ID!)\ {\ dequeuePullRequest(input:\ {id:\ $id})\ {\ clientMutationId\ }\ }
-     ---
-     > api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-     > api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-     > api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-FAIL binary tests/ci_gate_cases/queued.cases: three failed reads in a row are an error, and both steps are done, as the last read may be behind (3): stdout, gh calls not as wanted (< want, > got)
-     1,2c1,2
-     < never read as queued or waiting for auto-merge
-     < auto-merge is off and it is out of the merge queue
-     ---
-     > error gh api graphql -f o=o -f r=r -F n=12 -f query=query($o: String!, $r: String!, $n: Int!) { repository(owner: $o, name: $r) { pullRequest(number: $n) { id state headRefOid isInMergeQueue autoMergeRequest { enabledAt } mergeCommit { oid } mergeQueueEntry { state headCommit { oid } } timelineItems(last: 5, itemTypes: [REMOVED_FROM_MERGE_QUEUE_EVENT]) { nodes { ... on RemovedFromMergeQueueEvent { reason createdAt } } } } } }: gh stub: no answer recorded for: api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ } (3 reads in a row failed)
-     > its state is unknown: take it out of the merge queue and turn auto-merge off by hand
-     1c1
-     < 4
-     ---
-     > 3
-     1,5c1,3
-     < api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeStateStatus\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-     < api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeStateStatus\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-     < api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeStateStatus\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-     < api graphql -f id=PR_kwDO12 -f query=mutation($id:\ ID!)\ {\ disablePullRequestAutoMerge(input:\ {pullRequestId:\ $id})\ {\ clientMutationId\ }\ }
-     < api graphql -f id=PR_kwDO12 -f query=mutation($id:\ ID!)\ {\ dequeuePullRequest(input:\ {id:\ $id})\ {\ clientMutationId\ }\ }
-     ---
-     > api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-     > api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-     > api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-FAIL binary tests/ci_gate_cases/queued.cases: never read as queued or waiting for auto-merge in three reads (4), and both steps are done: stdout, exit code, gh calls not as wanted (< want, > got)
-     1,2c1,2
-     < the head is fedcba9, not abc1234, the head that was checked
-     < auto-merge is off and it is out of the merge queue
-     ---
-     > error gh api graphql -f o=o -f r=r -F n=12 -f query=query($o: String!, $r: String!, $n: Int!) { repository(owner: $o, name: $r) { pullRequest(number: $n) { id state headRefOid isInMergeQueue autoMergeRequest { enabledAt } mergeCommit { oid } mergeQueueEntry { state headCommit { oid } } timelineItems(last: 5, itemTypes: [REMOVED_FROM_MERGE_QUEUE_EVENT]) { nodes { ... on RemovedFromMergeQueueEvent { reason createdAt } } } } } }: gh stub: no answer recorded for: api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ } (3 reads in a row failed)
-     > its state is unknown: take it out of the merge queue and turn auto-merge off by hand
-     1c1
-     < 5
-     ---
-     > 3
-     1,3c1,3
-     < api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeStateStatus\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-     < api graphql -f id=PR_kwDO12 -f query=mutation($id:\ ID!)\ {\ disablePullRequestAutoMerge(input:\ {pullRequestId:\ $id})\ {\ clientMutationId\ }\ }
-     < api graphql -f id=PR_kwDO12 -f query=mutation($id:\ ID!)\ {\ dequeuePullRequest(input:\ {id:\ $id})\ {\ clientMutationId\ }\ }
-     ---
-     > api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-     > api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-     > api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-FAIL binary tests/ci_gate_cases/queued.cases: an open PR at another head is stopped (5): stdout, exit code, gh calls not as wanted (< want, > got)
-     1c1,2
-     < merged at head fedcba9, not abc1234, the head that was checked (merge commit 0123456)
-     ---
-     > error gh api graphql -f o=o -f r=r -F n=12 -f query=query($o: String!, $r: String!, $n: Int!) { repository(owner: $o, name: $r) { pullRequest(number: $n) { id state headRefOid isInMergeQueue autoMergeRequest { enabledAt } mergeCommit { oid } mergeQueueEntry { state headCommit { oid } } timelineItems(last: 5, itemTypes: [REMOVED_FROM_MERGE_QUEUE_EVENT]) { nodes { ... on RemovedFromMergeQueueEvent { reason createdAt } } } } } }: gh stub: no answer recorded for: api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ } (3 reads in a row failed)
-     > its state is unknown: take it out of the merge queue and turn auto-merge off by hand
-     1c1
-     < 6
-     ---
-     > 3
-     1c1,3
-     < api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeStateStatus\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-     ---
-     > api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-     > api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-     > api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-FAIL binary tests/ci_gate_cases/queued.cases: a merge at another head (6) stops nothing: stdout, exit code, gh calls not as wanted (< want, > got)
+ok   binary tests/ci_gate_cases/queued.cases: merged: the wait goes on until GitHub names the merge commit (0)
+ok   binary tests/ci_gate_cases/queued.cases: a removal since the enqueue is a dequeue: GitHub's reason, the merge group's red checks, and auto-merge off (1)
+ok   binary tests/ci_gate_cases/queued.cases: closed while it waits (1)
+ok   binary tests/ci_gate_cases/queued.cases: a deadline of 0 seconds ends the wait after one read, and the PR leaves the queue (2)
+ok   binary tests/ci_gate_cases/queued.cases: three failed reads in a row are an error, and both steps are done, as the last read may be behind (3)
+ok   binary tests/ci_gate_cases/queued.cases: never read as queued or waiting for auto-merge in three reads (4), and both steps are done
+ok   binary tests/ci_gate_cases/queued.cases: an open PR at another head is stopped (5)
+ok   binary tests/ci_gate_cases/queued.cases: a merge at another head (6) stops nothing
```

```diff
-37 case(s) on the binary, 8 failure(s)
+37 case(s) on the binary, 0 failure(s)
+every case passed on the binary
```

## ci_gate_cases_2_body exit

```diff
-1
+0
```

## ci_gate_cases_4_body stdout

```diff
-     1c1
-     < auto-merge is off and it is out of the merge queue
-     ---
-     > its state is unknown: take it out of the merge queue and turn auto-merge off by hand
-     1,3c1
-     < api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeStateStatus\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-     < api graphql -f id=PR_kwDO12 -f query=mutation($id:\ ID!)\ {\ disablePullRequestAutoMerge(input:\ {pullRequestId:\ $id})\ {\ clientMutationId\ }\ }
-     < api graphql -f id=PR_kwDO12 -f query=mutation($id:\ ID!)\ {\ dequeuePullRequest(input:\ {id:\ $id})\ {\ clientMutationId\ }\ }
-     ---
-     > api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-FAIL binary tests/ci_gate_cases/stop.cases: auto-merge on and queued: both steps are done: stdout, gh calls not as wanted (< want, > got)
-     1c1
-     < auto-merge is off; dequeuePullRequest failed (gh api graphql -f id=PR_kwDO12 -f query=mutation($id: ID!) { dequeuePullRequest(input: {id: $id}) { clientMutationId } }: GraphQL: Pull request is not in the merge queue (dequeuePullRequest)): take it out of the merge queue and turn auto-merge off by hand
-     ---
-     > its state is unknown: take it out of the merge queue and turn auto-merge off by hand
-     1,3c1
-     < api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeStateStatus\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-     < api graphql -f id=PR_kwDO12 -f query=mutation($id:\ ID!)\ {\ disablePullRequestAutoMerge(input:\ {pullRequestId:\ $id})\ {\ clientMutationId\ }\ }
-     < api graphql -f id=PR_kwDO12 -f query=mutation($id:\ ID!)\ {\ dequeuePullRequest(input:\ {id:\ $id})\ {\ clientMutationId\ }\ }
-     ---
-     > api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-FAIL binary tests/ci_gate_cases/stop.cases: auto-merge only: the dequeue GitHub refuses is left to do by hand: stdout, gh calls not as wanted (< want, > got)
-     1c1
-     < disablePullRequestAutoMerge failed (gh api graphql -f id=PR_kwDO12 -f query=mutation($id: ID!) { disablePullRequestAutoMerge(input: {pullRequestId: $id}) { clientMutationId } }: GraphQL: Pull request is not in the auto-merge state (disablePullRequestAutoMerge)); dequeuePullRequest failed (gh api graphql -f id=PR_kwDO12 -f query=mutation($id: ID!) { dequeuePullRequest(input: {id: $id}) { clientMutationId } }: exit 1): take it out of the merge queue and turn auto-merge off by hand
-     ---
-     > its state is unknown: take it out of the merge queue and turn auto-merge off by hand
-     1,3c1
-     < api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeStateStatus\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-     < api graphql -f id=PR_kwDO12 -f query=mutation($id:\ ID!)\ {\ disablePullRequestAutoMerge(input:\ {pullRequestId:\ $id})\ {\ clientMutationId\ }\ }
-     < api graphql -f id=PR_kwDO12 -f query=mutation($id:\ ID!)\ {\ dequeuePullRequest(input:\ {id:\ $id})\ {\ clientMutationId\ }\ }
-     ---
-     > api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-FAIL binary tests/ci_gate_cases/stop.cases: neither: both steps are tried, and each failure is named, one with no stderr by its exit: stdout, gh calls not as wanted (< want, > got)
-     1c1
-     < api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeStateStatus\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-     ---
-     > api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-FAIL binary tests/ci_gate_cases/stop.cases: a failed read leaves the state unknown, and nothing is tried: gh calls not as wanted (< want, > got)
-     1c1
-     < api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeStateStatus\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-     ---
-     > api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-FAIL binary tests/ci_gate_cases/stop.cases: a PR GitHub does not find leaves the state unknown: gh calls not as wanted (< want, > got)
-     1c1
-     < api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeStateStatus\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-     ---
-     > api graphql -f o=o -f r=r -F n=12 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\n\ \ id\ state\ headRefOid\ isInMergeQueue\ autoMergeRequest\ {\ enabledAt\ }\ mergeCommit\ {\ oid\ }\ mergeQueueEntry\ {\ state\ headCommit\ {\ oid\ }\ }\n\ \ timelineItems(last:\ 5,\ itemTypes:\ [REMOVED_FROM_MERGE_QUEUE_EVENT])\ {\ nodes\ {\ ...\ on\ RemovedFromMergeQueueEvent\ {\ reason\ createdAt\ }\ }\ }\ }\ }\ }
-FAIL binary tests/ci_gate_cases/stop.cases: the PR number is read as Python's int() reads it, spaces and leading zeros dropped: gh calls not as wanted (< want, > got)
+ok   binary tests/ci_gate_cases/stop.cases: auto-merge on and queued: both steps are done
+ok   binary tests/ci_gate_cases/stop.cases: auto-merge only: the dequeue GitHub refuses is left to do by hand
+ok   binary tests/ci_gate_cases/stop.cases: neither: both steps are tried, and each failure is named, one with no stderr by its exit
+ok   binary tests/ci_gate_cases/stop.cases: a failed read leaves the state unknown, and nothing is tried
+ok   binary tests/ci_gate_cases/stop.cases: a PR GitHub does not find leaves the state unknown
+ok   binary tests/ci_gate_cases/stop.cases: the PR number is read as Python's int() reads it, spaces and leading zeros dropped
```

```diff
-32 case(s) on the binary, 6 failure(s)
+32 case(s) on the binary, 0 failure(s)
+every case passed on the binary
```

## ci_gate_cases_4_body exit

```diff
-1
+0
```
