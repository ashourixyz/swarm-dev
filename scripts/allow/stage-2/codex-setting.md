---
story: codex-setting
pr: 1259
kind: stage
---

# usage says codex-review does nothing with codex = off

The story adds the `codex` setting.
With `codex = off`, `swarm.sh codex-review` prints `codex skipped: off`, exits 0 and starts no codex, so its line in swarm.sh's usage now says so.
The fixture is in tests/diff_fixtures_cmds.sh.

## usage stdout

```diff
 #   swarm.sh base <repo>                                    the base branch a repo's stories start from and its PRs go into
-#   swarm.sh codex-review <base>                            codex's review of this directory against origin/<base>, stopped after codex_minutes; with SWARM_STORY=<slug>, against that story's touches and Done when, and with SWARM_PR=<its PR URL> also shown the findings declined on that PR before
+#   swarm.sh codex-review <base>                            codex's review of this directory against origin/<base>, stopped after codex_minutes; with SWARM_STORY=<slug>, against that story's touches and Done when, and with SWARM_PR=<its PR URL> also shown the findings declined on that PR before; with codex = off, prints codex skipped: off and starts no codex
```
