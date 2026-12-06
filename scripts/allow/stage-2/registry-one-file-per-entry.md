---
story: registry-one-file-per-entry
pr: 1380
kind: stage
---

# config's usage line names --table

The settings moved to one file each in bin/settings/, and `swarm.sh config --table` now prints the table of them that docs/method.md held.
The usage comment that `swarm.sh` with no command prints names the new flag.
`swarm.sh config` itself prints the same bytes as before, so fx_config needs no hunk.

## usage stdout

```diff
-#   swarm.sh config [key]                                   the project's settings and where each came from, or one value
+#   swarm.sh config [key|--table]                           the project's settings and where each came from, or one value; --table: the table of every setting, its default and what it does, from bin/settings/
```
