---
story: swarm-doctor
pr: 1395
kind: stage
---

# usage names swarm.sh doctor

The story adds `swarm.sh doctor`, a read-only command that checks the machine for everything a first run needs, so swarm.sh's usage gains its line after config's.

## usage stdout

```diff
 #   swarm.sh config [key|--table]                           the project's settings and where each came from, or one value; --table: the table of every setting, its default and what it does, from bin/settings/
+#   swarm.sh doctor                                         read-only: one line per thing a first /swarm-dev:swarm needs (claude and this folder's trust, herdr, its version and this shell inside it, gh and its login, git and a GitHub origin, python3 3.9+, sha256sum or shasum, bash, codex with codex = on, the swarm binary, the merge allow rule with merge = agent): ok, or missing: with what it is for and the command that installs or fixes it here (brew, apt, else a link); exit 1 when any is missing
```
