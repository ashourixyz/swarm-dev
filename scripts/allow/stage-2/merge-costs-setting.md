---
story: merge-costs-setting
pr: 1311
kind: stage
---

# usage says codex-review does nothing with codex = off, from the stacked parent

This story's branch is stacked on codex-setting's (PR 1259), which is still open.
That story adds the `codex` setting, and its entry, `scripts/allow/stage-2/codex-setting.md`, allows this same usage line.
The differential run applies only the head's own story's entry, so this branch needs the line in an entry of its own.
This story itself changes no fixture's output: `merge_costs` ships `off`.
The fixture is in tests/diff_fixtures_cmds.sh.

## usage stdout

```diff
 #   swarm.sh base <repo>                                    the base branch a repo's stories start from and its PRs go into
-#   swarm.sh codex-review <base>                            codex's review of this directory against origin/<base>, stopped after codex_minutes; with SWARM_STORY=<slug>, against that story's touches and Done when, and with SWARM_PR=<its PR URL> also shown the findings declined on that PR before
+#   swarm.sh codex-review <base>                            codex's review of this directory against origin/<base>, stopped after codex_minutes; with SWARM_STORY=<slug>, against that story's touches and Done when, and with SWARM_PR=<its PR URL> also shown the findings declined on that PR before; with codex = off, prints codex skipped: off and starts no codex
```
