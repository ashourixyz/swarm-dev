---
story: retired-doctor-no-python
kind: fix
---

# doctor checks no python3

`swarm.sh doctor` no longer looks for python3 or its version, so the usage's line for doctor stops naming it, and its report has no python3 line.

## usage stdout

```diff
-#   swarm.sh doctor                                         read-only: one line per thing a first /swarm-dev:swarm needs (claude and this folder's trust, herdr, its version and this shell inside it, gh and its login, git and a GitHub origin, python3 3.9+, sha256sum or shasum, bash, codex with codex = on, the swarm binary, the merge allow rule with merge = agent): ok, or missing: with what it is for and the command that installs or fixes it here (brew, apt, else a link); exit 1 when any is missing
+#   swarm.sh doctor                                         read-only: one line per thing a first /swarm-dev:swarm needs (claude and this folder's trust, herdr, its version and this shell inside it, gh and its login, git and a GitHub origin, sha256sum or shasum, bash, codex with codex = on, the swarm binary, the merge allow rule with merge = agent): ok, or missing: with what it is for and the command that installs or fixes it here (brew, apt, else a link); exit 1 when any is missing
```

## retired_doctor stdout

```diff
-ok: python3: Python 3.12.0
```
