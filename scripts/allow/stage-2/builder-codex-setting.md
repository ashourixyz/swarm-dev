---
story: builder-codex-setting
pr: 1434
kind: fix
---

# config lists builder_codex

The story adds the `builder_codex` setting, which turns codex off for builders alone and keeps it on the plans.
`swarm.sh config` prints every setting in its files' order, so it now prints `builder_codex` at its default, after `codex`.
The fixture is in tests/diff_fixtures_cmds.sh.

## config stdout

```diff
 codex = on    (default)
+builder_codex = on    (default)
```
