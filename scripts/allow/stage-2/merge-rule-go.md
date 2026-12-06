---
story: merge-rule-go
pr: 1406
kind: stage
---

# The binary gains _merge-rule, which decides the merge-rule check

The story moves merge_allowed's inline Python and merge_rule_stop's line into Go, as the binary's `_merge-rule` entry.
Bash's merge_rule_stop, merge_allowed and claude_settings now run that entry, so swarm.sh's own output does not change: the init fixtures in tests/diff_fixtures_merge_rule.sh are clean.
The body fixture, fx_merge_rule_body in the same file, runs the tree's binary as `_merge-rule stop`, not through swarm.sh.
The base tree's binary has no such entry, so it says so on stderr and exits 2.
This tree prints the stop line on stdout and exits 0.

## merge_rule_body stdout

```diff
^
+no conductor started: merge = agent and no allow rule for swarm.sh merge in cc/settings.json, .claude/settings.json, .claude/settings.local.json; add "Bash(swarm.sh merge *)" to permissions.allow in one of them (swarm.sh init checks it)
```

## merge_rule_body stderr

```diff
-swarm: the binary has no command '_merge-rule'
```

## merge_rule_body exit

```diff
-2
+0
```
