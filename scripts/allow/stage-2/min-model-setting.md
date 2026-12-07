---
story: min-model-setting
pr: 1394
kind: fix
---

# config lists min_model

The story adds the `min_model` setting, the lowest model `swarm.sh policy` gives a Claude role.
`swarm.sh config` prints every setting in its files' order, so it now prints `min_model` at its default, between `sonnet_share` and `risky_effort`.
The fixture is in tests/diff_fixtures_cmds.sh.

## config stdout

```diff
 sonnet_share = 0    (default)
+min_model = sonnet    (default)
 risky_effort = xhigh    (default)
```
