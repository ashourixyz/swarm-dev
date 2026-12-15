---
story: review-required-handoff
kind: fix
---

# flow's held table counts review holds

`swarm.sh merge` now holds a PR GitHub refuses only for a required review, with `hold=review`.
flow's merges section counts those under a `review` column of its own, between `money` and `unmarked`, so they no longer count as `unmarked`.
None of these fixtures has a review hold, so the new column is 0 on every row.

## flow_merges stdout

```diff
-day	dropped_lines	protected	money	unmarked
-2026-10-01	1	1	1	2
-2026-10-02	1	0	0	0
-2026-10-03	0	0	1	0
+day	dropped_lines	protected	money	review	unmarked
+2026-10-01	1	1	1	0	2
+2026-10-02	1	0	0	0	0
+2026-10-03	0	0	1	0	0
```

## flow_merges_body stdout

```diff
-day	dropped_lines	protected	money	unmarked
-2026-10-01	1	1	1	2
-2026-10-02	1	0	0	0
-2026-10-03	0	0	1	0
+day	dropped_lines	protected	money	review	unmarked
+2026-10-01	1	1	1	0	2
+2026-10-02	1	0	0	0	0
+2026-10-03	0	0	1	0	0
```

## flow_runner_self stdout

```diff
-day	dropped_lines	protected	money	unmarked
-2026-11-13	0	1	0	1
+day	dropped_lines	protected	money	review	unmarked
+2026-11-13	0	1	0	0	1
```
