---
story: touches-section-clash
pr: 1429
kind: fix
---

# usage says the new part rule

Two touches parts on one file now clash when they are the same, or when one starts with the other word by word, not when they share only a first word.
The usage line for `story` says so.

## usage stdout

```diff
-#   swarm.sh story [--strict] <slug>                        build one <board>/stories/<slug>.md; warn when another epic's open story touches the same part (by its first word) of a file or both name the bare file, and with --strict refuse
+#   swarm.sh story [--strict] <slug>                        build one <board>/stories/<slug>.md; warn when another epic's open story touches the same part (or one that starts with it) of a file or both name the bare file, and with --strict refuse
```
