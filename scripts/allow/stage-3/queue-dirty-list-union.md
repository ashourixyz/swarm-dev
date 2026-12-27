---
story: queue-dirty-list-union
kind: fix
---

# swarm.sh merge resolves a list-file conflict the merge queue will not take

A story PR that GitHub reads as DIRTY, or that the queue drops for `merge_conflict`, went back to its builder even when only append-only list files conflicted.
merge now runs the resolve it already ran on GitHub's 422, waits for the new head's CI and enqueues that head.
Both fixtures are this story's own (tests/diff_fixtures_merge_union.sh).
In merge_union_queue_dirty only the list file conflicts, so merge resolves it and the queue merges the new head.
In merge_union_queue_dequeued bin/y.sh conflicts too, so merge says why it resolved nothing and refuses as before.

## merge_union_queue_dirty stdout

```diff
 queued: s #7 (head a80ceae); waiting for the merge queue
+resolved: https://github.com/o/r/pull/7's conflict with main was only in docs/port/swarm-names.tsv, where both sides only added lines: merge kept both sides (ours, then theirs) in f001e75, a signed commit it pushed to story/s
+base merged: https://github.com/o/r/pull/7 is now f001e75 (a80ceae with main merged in); waiting up to 60s for its CI
+swarm: wait-pr: the GraphQL read of o/r failed (gh: Not Found (HTTP 404)), so polls read it by REST until one succeeds
+head f001e7539c3b18530ede9104230d8ac7ac50bc1c
+green:
+  test (success)
+queued: s #7 (head f001e75); waiting for the merge queue
+merged: #7 through the merge queue (head f001e75, merge commit aaaaaaa); waiting for CI on main
+main-ci: ok
+deleted: <root>/proj/docs/stories/s.md
```

```diff
 api graphql -f id=PR_7 -f query=mutation($id: ID!) { disablePullRequestAutoMerge(input: {pullRequestId: $id}) { clientMutationId } }
+pr view 7 --repo o/r --json isCrossRepository
+pr merge 7 --repo o/r --auto --match-head-commit f001e7539c3b18530ede9104230d8ac7ac50bc1c
```

```diff
-merge	s	#7 conflicts with main (GitHub reads it DIRTY), and the merge queue never takes a PR that conflicts (auto-merge is off), which only the builder can resolve: merge origin/main in, push, and merge the new head
+merge	s	base-resolved f001e7539c3b18530ede9104230d8ac7ac50bc1c
+merge	s	base-merged f001e7539c3b18530ede9104230d8ac7ac50bc1c from a80ceae5c43c69d5a05113b4da391a5281e936dd
+first-green	s	ok
+merge	s	ok
+main-ci	s	ok
+reconcile	s	ok (finished)
```

```diff
-a80ceae5c43c69d5a05113b4da391a5281e936dd
-parents d593939b93624795a232b77facacf023cdd0cf72
-docs/port/swarm-names.tsv
+f001e7539c3b18530ede9104230d8ac7ac50bc1c
+parents a80ceae5c43c69d5a05113b4da391a5281e936dd b1511dafec70ea73f96d1a1ba70fc389748d6494
+Merge main into story/s, keeping both sides of docs/port/swarm-names.tsv
+
+GitHub could not merge main in: it conflicted only in append-only list files, where both sides only added lines. swarm.sh merge kept both sides' lines, ours then theirs.
+
+Co-Authored-By: Test Bot <bot@example.com>
```

```diff
 SWARM_P2	bin/p2.sh
+SWARM_M1	bin/m1.sh
```

## merge_union_queue_dirty stderr

```diff
-swarm: merge: #7 conflicts with main (GitHub reads it DIRTY), and the merge queue never takes a PR that conflicts (auto-merge is off), which only the builder can resolve: merge origin/main in, push, and merge the new head
```

## merge_union_queue_dirty exit

```diff
-1
+0
```

## merge_union_queue_dequeued stdout

```diff
 queued: s #7 (head aca8ef5); waiting for the merge queue
+not resolved: https://github.com/o/r/pull/7's conflict with main: bin/y.sh conflicts too, and it is not one of the append-only list files
```

```diff
 pr merge 7 --repo o/r --auto --match-head-commit aca8ef535101a3d5b503eefc1349b70cb488ba6f
+pr view 7 --repo o/r --json isCrossRepository
```
