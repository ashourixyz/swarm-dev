---
story: tidy-minutes-setting
pr: 1579
kind: fix
---

# config lists tidy_minutes

The story adds the `tidy_minutes` setting, which nothing reads yet: the drive's tidy timer and `swarm.sh optimise` will.
`swarm.sh config` prints every setting in its files' order, so it now prints `tidy_minutes` at its default, after `stack_on_clash`.
The fixture is in tests/diff_fixtures_cmds.sh.

## config stdout

```diff
 stack_on_clash = off    (default)
+tidy_minutes = 60    (default)
 wake_action_floor = off    (default)
```
