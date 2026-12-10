---
story: flowr-runner-switch
kind: stage
---

# flow runs its sections through the binary's _flow-sections, and flow_report.py is gone

flow_sections now runs `swarm.sh`'s binary as `_flow-sections` in place of `python3 bin/lib/flow_report.py`, with the same arguments and environment.
Every flow fixture prints the same on a base that still has the Python runner, fx_flow_sections and fx_flow_sections_body among them.
The one difference is the usage line for flow, which named `bin/lib/flow_*.py` and now names the markers in `bin/sections/flow/`.

## usage stdout

```diff
-#   swarm.sh flow [--since YYYY-MM-DD] [--until YYYY-MM-DD] [--epic <slug>] [--no-cache]  one section per bin/lib/flow_*.py: cost (tokens and estimated cost per role), features (each docs/features.tsv feature's uses, metric, baseline, and delete? when unused or unmeasured), merges (stories finished per day, then merge's holds per day by kind), reviewers (findings raised, fixed and declined per reviewer and kind, the split critic's fixes beside its escaped split-gaps per split, and review rounds per PR), throughput (per epic: builders at once, stories per chain, review wait, stacked starts)
+#   swarm.sh flow [--since YYYY-MM-DD] [--until YYYY-MM-DD] [--epic <slug>] [--no-cache]  one section per marker in bin/sections/flow/: cost (tokens and estimated cost per role), features (each docs/features.tsv feature's uses, metric, baseline, and delete? when unused or unmeasured), merges (stories finished per day, then merge's holds per day by kind), reviewers (findings raised, fixed and declined per reviewer and kind, the split critic's fixes beside its escaped split-gaps per split, and review rounds per PR), throughput (per epic: builders at once, stories per chain, review wait, stacked starts)
```
