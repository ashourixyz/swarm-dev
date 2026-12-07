---
story: stack-on-clash
pr: 1401
kind: stage
---

# config lists stack_on_clash

The story adds the `stack_on_clash` setting, which lets a ready story start stacked on the one open PR it clashes with.
`swarm.sh config` prints every setting in its files' order, so it now prints `stack_on_clash` at its default, after `plan_parallel`.
The fixture is in tests/diff_fixtures_cmds.sh.

## config stdout

```diff
 plan_parallel = 3    (default)
+stack_on_clash = off    (default)
```
