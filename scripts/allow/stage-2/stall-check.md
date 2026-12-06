---
story: stall-check
pr: 1405
kind: stage
---

# usage names swarm.sh stalls

The story adds `swarm.sh stalls`, a read-only command that lists every stall next's 30-second limit can cut, so swarm.sh's usage gains its line after doctor's.

## usage stdout

```diff
 #   swarm.sh doctor                                         read-only: one line per thing a first /swarm-dev:swarm needs (claude and this folder's trust, herdr, its version and this shell inside it, gh and its login, git and a GitHub origin, python3 3.9+, sha256sum or shasum, bash, codex with codex = on, the swarm binary, the merge allow rule with merge = agent): ok, or missing: with what it is for and the command that installs or fixes it here (brew, apt, else a link); exit 1 when any is missing
+#   swarm.sh stalls                                         read-only, with no time limit: one line per stall, with its age and exit, in next's idle: and wait --lead's unmerged: forms: a ready story with no build past queue_minutes, a blocked story whose depends_on have all merged, a ready story whose PR's head passed review and nobody merged or handed on, and a conductor herdr shows idle with such ready stories; no line when nothing stalls
```
