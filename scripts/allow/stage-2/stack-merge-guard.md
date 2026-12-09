---
story: stack-merge-guard
pr: 1653
kind: fix
---

# A story start writes the guard's record

A build started on the base now writes an empty `.swarm/stack/<slug>`, through `_stack-allow set`.
The guard hook reads that record to tell a build that may merge no other story's branch from one started before the record existed.
A stacked start writes the parents it merged in there instead.
The record is empty, so each fixture gains its `written` line and no file content.
The fixtures are in tests/diff_fixtures_goal.sh.

## goal_entry files

```diff
 written <root>/proj/.swarm/events.tsv
+written <root>/proj/.swarm/stack/gl1
 written <root>/proj/.swarm/state/gl1
```

## goal_entry_none files

```diff
 written <root>/proj/.swarm/events.tsv
+written <root>/proj/.swarm/stack/gl1
 written <root>/proj/.swarm/state/gl1
```

## goal_entry_refused files

```diff
 written <root>/proj/.swarm/events.tsv
+written <root>/proj/.swarm/stack/gl1
 written <root>/proj/.swarm/state/gl1
```

## goal_entry_pasted_set files

```diff
 written <root>/proj/.swarm/events.tsv
+written <root>/proj/.swarm/stack/gl1
 written <root>/proj/.swarm/state/gl1
```
