---
story: optimise-command
pr: 1387
kind: stage
---

# usage names swarm.sh optimise

The story adds `swarm.sh optimise`, a read-only command that prints what in the repo slows the swarm down, so swarm.sh's usage gains its line after flow's.

## usage stdout

```diff
 #   swarm.sh flow [--since YYYY-MM-DD] [--until YYYY-MM-DD] [--epic <slug>] [--no-cache]  one section per bin/lib/flow_*.py: cost (tokens and estimated cost per role), features (each docs/features.tsv feature's uses, metric, baseline, and delete? when unused or unmeasured), merges (stories finished per day, then merge's holds per day by kind), reviewers (findings raised, fixed and declined per reviewer and kind, the split critic's fixes beside its escaped split-gaps per split, and review rounds per PR), throughput (per epic: builders at once, stories per chain, review wait, stacked starts)
+#   swarm.sh optimise [--file <n>[,<n>...]]                read-only: what in the repo slows the swarm down, one numbered line per finding, worst first, each with its evidence and the fix it suggests: CI (slowest jobs and test files, flaky checks, required checks the merge queue never runs or that never fail), clash holds by file, false merge holds by kind, local test times against CI, and settings that do not fit the repo's numbers; --file <n>,...: also write those findings as later stories in one board PR (swarm.sh board-pr)
```
