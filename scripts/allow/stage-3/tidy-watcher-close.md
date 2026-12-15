---
story: tidy-watcher-close
kind: fix
---

# tidy keeps a done agent whose session log shows a live task other than a swarm.sh wait

tidy closed a done or idle agent's pane once its story left origin's board, whatever still ran in it.
A review agent whose background swarm.sh merge still waited for CI on main read done in herdr, and tidy closed it mid-merge.
Now the pane closes only when the agent's session log shows its turn ended with only swarm.sh waits live (bgtasks.Between).
In fx_tidy_live_merge a live merge keeps the pane, in fx_tidy_live_test a live make test does, and in fx_tidy_no_log a missing session log does.
Each is kept and named, so herdr closes no pane, its tab record stays, and no pane-closed line is written.

## tidy_live_merge stdout

```diff
-  close review-merger (done; its story left the board)  [epic-a w:2]
-closed 1
+  keep review-merger (done; its story left the board, but a background swarm.sh merge of its still runs)  [epic-a w:2]
+no pane to close
```

## tidy_live_merge files

```diff
-deleted <root>/proj/.swarm/state/epic-a
```

## tidy_live_merge file:<root>/proj/.swarm/events.tsv

```diff
-<time>	pane-closed	review-merger	w:1	ok ~~ pane=w:2 slug=review-merger role=code version=<version>
```

## tidy_live_merge calls:fg

```diff
-herdr pane close w:2
```

## tidy_live_test stdout

```diff
-  close tester (done; its story left the board)  [epic-a w:2]
-closed 1
+  keep tester (done; its story left the board, but a background task of its that is no swarm.sh wait still runs)  [epic-a w:2]
+no pane to close
```

## tidy_live_test files

```diff
-deleted <root>/proj/.swarm/state/epic-a
```

## tidy_live_test file:<root>/proj/.swarm/events.tsv

```diff
-<time>	pane-closed	tester	w:1	ok ~~ pane=w:2 slug=tester role=code version=<version>
```

## tidy_live_test calls:fg

```diff
-herdr pane close w:2
```

## tidy_no_log stdout

```diff
-  close nolog (done; its story left the board)  [epic-a w:2]
-closed 1
+  keep nolog (done; its story left the board, but no session log of its could be read, so whether a background task of its still runs is unknown)  [epic-a w:2]
+no pane to close
```

## tidy_no_log files

```diff
-deleted <root>/proj/.swarm/state/epic-a
```

## tidy_no_log file:<root>/proj/.swarm/events.tsv

```diff
-<time>	pane-closed	nolog	w:1	ok ~~ pane=w:2 slug=nolog role=code version=<version>
```

## tidy_no_log calls:fg

```diff
-herdr pane close w:2
```
