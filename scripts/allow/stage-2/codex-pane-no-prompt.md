---
story: codex-pane-no-prompt
pr: 1509
kind: fix
---

# config lists codex_web

The story adds the `codex_web` setting, which sets whether a codex agent started in a pane may search the web.
`swarm.sh config` prints every setting in its files' order, so it now prints `codex_web` at its default, after `codex_minutes`.
The fixture is in tests/diff_fixtures_cmds.sh.

## config stdout

```diff
 codex_minutes = 10    (default)
+codex_web = live    (default)
```
