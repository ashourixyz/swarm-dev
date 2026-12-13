---
story: lead-queue-merge-costs
kind: fix
---

# flow's lead_queue lifts a money review's wait under merge_costs = on

With merge = agent and merge_costs = on, swarm.sh merge merges a PR whose story has costs: money, so its review no longer waits on the user.
The fixture's mu has a costs: block list naming money: its 90-minute wait on 11-11 goes, and the closing row loses that item.
omega's review, of a story no file or commit has, still waits 60 minutes in both trees, as merge_costs never lifts a story it cannot read.

## flow_lead_queue_costs_on stdout

```diff
-2026-11-11	1	90	90	-
```

```diff
-6	75	540	540
+5	60	540	540
```
