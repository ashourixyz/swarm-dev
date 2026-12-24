---
story: lead-conflict-settle
kind: fix
---

# A conflict: line waits for a second heads pass

wait --lead prints a `conflict:` line only once two heads passes have read the PR's head as conflicting, since GitHub can read a new PR as conflicting and then, minutes later, as mergeable.
The fixtures of tests/diff_fixtures_lead_prs.sh and tests/diff_fixtures_lead_stuck.sh that print a conflict: line seed .swarm/lead/pr-heads with a conflict an earlier pass read, so they print as before.
The two fixtures of tests/diff_fixtures_conflict_settle.sh read one PR with no such record.

- conflict_settle_one: the one poll is the first pass to read the conflict, so it prints no line and wakes no one, where the base tree printed the line, logged lead-woken and exited 0.
- conflict_settle_two: the base tree printed the line on the run's first pass; this tree prints it on the second, a heads pass more of reads later.

## conflict_settle_one stdout

```diff
-conflict: cs-c https://github.com/o/r/pull/7, exit: tell its builder to merge the base in
-exit 0
+exit 1
```

```diff
-conflict: cs-c https://github.com/o/r/pull/7, exit: tell its builder to merge the base in
+
```

## conflict_settle_one exit

```diff
-0
+1
```

## conflict_settle_one files

```diff
-written <root>/proj/.swarm/events.tsv
```

## conflict_settle_one file:<root>/proj/.swarm/lead/seen

```diff
-conflict: cs-c https://github.com/o/r/pull/7, exit: tell its builder to merge the base in
+
```

## conflict_settle_two file:<root>/fx/list.n

```diff
-1
+2
```

## conflict_settle_two file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh wait	api repos/o/r/commits/:id/status	rest	paginate	0
+<time>	-	swarm.sh wait	pr list	graphql	-	0
+<time>	-	swarm.sh wait	api graphql	graphql	-	1
+<time>	-	swarm.sh wait	api repos/o/r/commits/main	rest	-	0
+<time>	-	swarm.sh wait	api repos/o/r/commits/:id/check-runs	rest	paginate	0
+<time>	-	swarm.sh wait	api repos/o/r/commits/:id/status	rest	paginate	0
```

## conflict_settle_two calls:fg

```diff
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100
+herdr agent list
+gh pr list -R o/r --state open --limit 1000 --json url\,headRefName\,headRefOid\,mergeable\,statusCheckRollup\,createdAt\,isCrossRepository
+gh api graphql -f o=o -f r=r -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequests\(states:\ OPEN\,\ first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ number\ url\ headRefName\ isCrossRepository\ isInMergeQueue\ timelineItems\(last:\ 1\,\ itemTypes:\ \[ADDED_TO_MERGE_QUEUE_EVENT\,\ REMOVED_FROM_MERGE_QUEUE_EVENT\]\)\ \{\ nodes\ \{\ __typename\ ...\ on\ RemovedFromMergeQueueEvent\ \{\ createdAt\ reason\ \}\ \}\ \}\ \}\ \}\ \}\ \}
+gh api --jq .sha repos/o/r/commits/main
+gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/check-runs\?per_page=100
+gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100
```

