---
story: lead-queue-failed-read
kind: fix
---

# wait --lead prints an unread: line for a review item whose head it cannot read

A review item whose head the heads pass cannot read, on a line the seen file does not hold, now prints its unread: line, and wait --lead wakes the lead on it once.
Before, it printed nothing and warned nowhere.
The fixtures are `review_unread` (gh pr view fails on the first run, then reads green) and `review_unread_again` (it fails on both runs, so the second prints nothing: the seen file holds the line).
prq-fixtures' heads-failure fixtures, `lead_prs_view_fails` and `lead_prs_gate_fails`, print no unread: line and need no hunk: their first run reads the head green, so the item's merge: line is in the seen file when the read fails, and it keeps that line.

## review_unread stdout

```diff
-exit 1
+unread: lp-ur https://github.com/o/r/pull/7 (wait --lead could not read a PR's head, CI or review-bot threads: gh failed or timed out), exit: check gh auth status and that gh can see the repo, and tell the user if either fails
+exit 0
```

## review_unread file:<root>/proj/.swarm/events.tsv

```diff
^
+<time>	lead-woken	lp-ur	w:lead	ok (unread) ~~ version=<version>
```

## review_unread file:<root>/proj/.swarm/lead/events-at

```diff
-0 <inode>
+75 <inode>
```

## review_unread_again stdout

```diff
^
-exit 1
+unread: lp-ua https://github.com/o/r/pull/7 (wait --lead could not read a PR's head, CI or review-bot threads: gh failed or timed out), exit: check gh auth status and that gh can see the repo, and tell the user if either fails
+exit 0
```

```diff
-
+unread: lp-ua https://github.com/o/r/pull/7 (wait --lead could not read a PR's head, CI or review-bot threads: gh failed or timed out), exit: check gh auth status and that gh can see the repo, and tell the user if either fails
```

## review_unread_again files

```diff
 written <root>/fx/list.n
+written <root>/proj/.swarm/events.tsv
```

## review_unread_again file:<root>/proj/.swarm/events.tsv

```diff
^
+<time>	lead-woken	lp-ua	w:lead	ok (unread) ~~ version=<version>
```

## review_unread_again file:<root>/proj/.swarm/lead/events-at

```diff
-0 <inode>
+75 <inode>
```

## review_unread_again file:<root>/proj/.swarm/lead/seen

```diff
-
+unread: lp-ua https://github.com/o/r/pull/7 (wait --lead could not read a PR's head, CI or review-bot threads: gh failed or timed out), exit: check gh auth status and that gh can see the repo, and tell the user if either fails
```
