---
story: lead-idle-builder
kind: fix
---

# wait --lead names a builder left idle with uncommitted edits and no background task running

wait --lead now prints an idle-builder: line for a ready story's builder that has sat idle `queue_minutes` with uncommitted edits and no background task running, and wakes the lead on it once.
Before, nothing named such a builder.
The fixtures are `idle_builder_ended` (its record an hour old, its background test run ended unnotified: the line, the wake, and the test-run read of its pane that a due record makes), `idle_builder_running` (the same builder with its task running: no line, and its record goes) and `idle_builder_first` (no record: no line, and the first poll starts its clock).
A poll writes the record only when it changes, and only a ready story with a worktree is a candidate, so most fixtures do not change.
Five do, as each has a ready story's builder idle in the poll's herdr list with a worktree: `lead_queue_unpushed_pushed` and the four `lead_stuck_sign_*` fixtures.
Their first poll starts each such builder's clock in `.swarm/lead/idle-builders`, whose first idle poll lp_poll_script's poll.sh now masks as `<epoch>`.
In the four sign fixtures that poll also makes the claude agents read, which the stuck: lines made in none of them, so `fx/claude.calls` gains its one `agents --json` line.

## idle_builder_ended stdout

```diff
-exit 1
+idle-builder: ib (idle 30 min with uncommitted edits and no background task running), exit: swarm.sh tell ib nudge <file>
+exit 0
```

```diff
-
+idle-builder: ib (idle 30 min with uncommitted edits and no background task running), exit: swarm.sh tell ib nudge <file>
```

## idle_builder_ended exit

```diff
-1
+0
```

## idle_builder_ended files

```diff
 written <root>/fx/list.n
+written <root>/proj/.swarm/events.tsv
```

## idle_builder_ended file:<root>/proj/.swarm/events.tsv

```diff
^
+<time>	lead-woken	ib	w:lead	ok (idle-builder) ~~ version=<version>
```

## idle_builder_ended file:<root>/proj/.swarm/lead/seen

```diff
-
+idle-builder: ib (idle 30 min with uncommitted edits and no background task running), exit: swarm.sh tell ib nudge <file>
```

## idle_builder_ended calls:fg

```diff
 gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100
+herdr pane process-info --pane w:b
```

## idle_builder_running file:<root>/proj/.swarm/lead/idle-builders

```diff
-ib <epoch> <epoch>
```

## idle_builder_first files

```diff
 written <root>/proj/.swarm/lead/held
+written <root>/proj/.swarm/lead/idle-builders
```

## idle_builder_first file:<root>/proj/.swarm/lead/idle-builders

```diff
^
+ib <epoch> <epoch>
```

## lead_queue_unpushed_pushed files

```diff
 written <root>/proj/.swarm/lead/held
+written <root>/proj/.swarm/lead/idle-builders
```

## lead_queue_unpushed_pushed file:<root>/proj/.swarm/lead/idle-builders

```diff
^
+lq-pu - <epoch>
```

## lead_stuck_sign_committed files

```diff
^
+written <root>/fx/claude.calls
```

```diff
 written <root>/proj/.swarm/lead/held
+written <root>/proj/.swarm/lead/idle-builders
```

## lead_stuck_sign_committed file:<root>/fx/claude.calls

```diff
^
+agents --json
```

## lead_stuck_sign_committed file:<root>/proj/.swarm/lead/idle-builders

```diff
^
+ls-a - <epoch>
+ls-b - <epoch>
```

## lead_stuck_sign_dirty files

```diff
^
+written <root>/fx/claude.calls
```

```diff
 written <root>/proj/.swarm/lead/held
+written <root>/proj/.swarm/lead/idle-builders
```

## lead_stuck_sign_dirty file:<root>/fx/claude.calls

```diff
^
+agents --json
```

## lead_stuck_sign_dirty file:<root>/proj/.swarm/lead/idle-builders

```diff
^
+ls-a - <epoch>
```

## lead_stuck_sign_git_fails files

```diff
^
+written <root>/fx/claude.calls
```

```diff
 written <root>/proj/.swarm/lead/held
+written <root>/proj/.swarm/lead/idle-builders
```

## lead_stuck_sign_git_fails file:<root>/fx/claude.calls

```diff
^
+agents --json
+agents --json
```

## lead_stuck_sign_git_fails file:<root>/proj/.swarm/lead/idle-builders

```diff
^
+ls-a - <epoch>
```

## lead_stuck_sign_sorted files

```diff
^
+written <root>/fx/claude.calls
```

```diff
 written <root>/proj/.swarm/lead/held
+written <root>/proj/.swarm/lead/idle-builders
```

## lead_stuck_sign_sorted file:<root>/fx/claude.calls

```diff
^
+agents --json
```

## lead_stuck_sign_sorted file:<root>/proj/.swarm/lead/idle-builders

```diff
^
+ls-a - <epoch>
+ls-z - <epoch>
```
