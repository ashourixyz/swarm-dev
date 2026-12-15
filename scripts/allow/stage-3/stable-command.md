---
story: stable-command
kind: stage
---

# usage names swarm.sh stable

The story adds `swarm.sh stable [--after] <tag>`, a read-only command that checks a release tag before the lead moves `stable` to it and prints the three commands that move it, so swarm.sh's usage gains its line after `merge --lead`'s.
The fixture is `usage`.

## usage stdout

```diff
 #   swarm.sh merge --lead [--head <sha>] <pr-url>           merge a green PR the lead opened that no story or epic lists, under merge = agent alone, as the lead's own: held as a story PR is for a protected path and dropped base lines, and as a board PR is for a costs: line; refused when it is on a story/<slug> branch, or when its base has code its head lacks; it waits for CI on the merge commit, with no reconcile
+#   swarm.sh stable [--after] <tag>                         read-only: check a release tag before stable moves to it (its release files, their digests, checksums and attestations, prerelease on its commit, stable behind it, one locked ruleset) and print each miss and exit 1, or print the three commands that move stable (turn the locked ruleset off, push the commit to stable, turn it on) and exit 0, running none; --after: exit 0 only when stable and prerelease are on the tag and the locked ruleset is active; exit 2 for a bad tag (before any call) or a read that failed or was cut
```
