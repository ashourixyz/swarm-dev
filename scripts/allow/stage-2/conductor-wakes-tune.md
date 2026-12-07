---
story: conductor-wakes-tune
pr: 1444
kind: stage
---

# config lists wake_action_floor

The story adds the `wake_action_floor` setting, which lets a conductor's watch hold a `no-checks` line that rarely leads to action.
`swarm.sh config` prints every setting in its files' order, so it now prints `wake_action_floor` at its default, after `stack_on_clash`.
The fixture is in tests/diff_fixtures_cmds.sh.

## config stdout

```diff
 stack_on_clash = off    (default)
+wake_action_floor = off    (default)
```
