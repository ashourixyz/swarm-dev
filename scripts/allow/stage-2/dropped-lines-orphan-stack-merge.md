---
story: dropped-lines-orphan-stack-merge
kind: fix
---

# _dropped-lines takes the PR it checks

`_dropped-lines` gains `--pr <PR URL>`, which `dropped_lines` passes.
With it, a stacked build's merge of a parent's branch that no merged PR lists is checked against the squash of a PR it is stacked on, when that squash holds what the merge brought in.
Its usage line names the new flag.
The fixture is in tests/diff_fixtures_dropped_entry.sh.

## dropped_entry_usage stdout

```diff
-usage: swarm.sh _dropped-lines <repo-dir> <base> <head> [--own <path>] [--merged <sha>:<squash>]... [<merge sha>...]
+usage: swarm.sh _dropped-lines <repo-dir> <base> <head> [--own <path>] [--merged <sha>:<squash>]... [--pr <PR URL>] [<merge sha>...]
```
