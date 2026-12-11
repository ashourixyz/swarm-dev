---
story: patch-gate-switch
kind: stage
---

# next's gh repo view moves from a background step to the foreground

The patch gate now runs in the binary (`_reader release-fixes`), so the origin read's `gh repo view` is a child of the binary, which bash waits on.
In bash, origin_nwo made that call on the left of a pipeline (`within ... gh repo view ... | json ...`), which the run files as a background step of `swarm.sh next`.
The call, its arguments and every other call are unchanged; only where the run files it moves.
The retro and stage fixtures below reach next's release arm the same way, so their call moves too.

## gate_next_tests_only calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner
```

## gate_next_tests_only calls:fg

```diff
^
+gh repo view <root>/origin.git --json nameWithOwner
```

## gate_next_port_listed calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner
```

## gate_next_port_listed calls:fg

```diff
^
+gh repo view <root>/origin.git --json nameWithOwner
```

## gate_next_port_unlisted calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner
```

## gate_next_port_unlisted calls:fg

```diff
^
+gh repo view <root>/origin.git --json nameWithOwner
```

## gate_next_port_self_listed calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner
```

## gate_next_port_self_listed calls:fg

```diff
^
+gh repo view <root>/origin.git --json nameWithOwner
```

## gate_next_neither calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner
```

## gate_next_neither calls:fg

```diff
^
+gh repo view <root>/origin.git --json nameWithOwner
```

## gate_next_port_x calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner
```

## gate_next_port_x calls:fg

```diff
^
+gh repo view <root>/origin.git --json nameWithOwner
```

## gate_next_cached calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner
```

## gate_next_cached calls:fg

```diff
^
+gh repo view <root>/origin.git --json nameWithOwner
```

## gate_next_cached_empty calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner
```

## gate_next_cached_empty calls:fg

```diff
^
+gh repo view <root>/origin.git --json nameWithOwner
```

## gate_next_fix_true calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner
```

## gate_next_fix_true calls:fg

```diff
^
+gh repo view <root>/origin.git --json nameWithOwner
```

## gate_next_fix_main calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner
```

## gate_next_fix_main calls:fg

```diff
^
+gh repo view <root>/origin.git --json nameWithOwner
```

## gate_next_fix_main_docs calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner
```

## gate_next_fix_main_docs calls:fg

```diff
^
+gh repo view <root>/origin.git --json nameWithOwner
```

## gate_next_fix_main_long calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner
```

## gate_next_fix_main_long calls:fg

```diff
^
+gh repo view <root>/origin.git --json nameWithOwner
```

## gate_next_fix_x calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner
```

## gate_next_fix_x calls:fg

```diff
^
+gh repo view <root>/origin.git --json nameWithOwner
```

## gate_next_dependabot calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner
```

## gate_next_dependabot calls:fg

```diff
^
+gh repo view <root>/origin.git --json nameWithOwner
```

## gate_next_renovate calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner
```

## gate_next_renovate calls:fg

```diff
^
+gh repo view <root>/origin.git --json nameWithOwner
```

## gate_next_bot_bin calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner
```

## gate_next_bot_bin calls:fg

```diff
^
+gh repo view <root>/origin.git --json nameWithOwner
```

## gate_next_user_dependabot calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner
```

## gate_next_user_dependabot calls:fg

```diff
^
+gh repo view <root>/origin.git --json nameWithOwner
```

## gate_next_gh_fails calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner
```

## gate_next_gh_fails calls:fg

```diff
^
+gh repo view <root>/origin.git --json nameWithOwner
```

## retro_next_covers_late calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner
```

## retro_next_covers_late calls:fg

```diff
^
+gh repo view <root>/origin.git --json nameWithOwner
```

## retro_next_done calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner
```

## retro_next_done calls:fg

```diff
^
+gh repo view <root>/origin.git --json nameWithOwner
```

## retro_next_none calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner
```

## retro_next_none calls:fg

```diff
^
+gh repo view <root>/origin.git --json nameWithOwner
```

## retro_next_note calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner
```

## retro_next_note calls:fg

```diff
^
+gh repo view <root>/origin.git --json nameWithOwner
```

## stage_next_base_copy calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner
```

## stage_next_base_copy calls:fg

```diff
^
+gh repo view <root>/origin.git --json nameWithOwner
```

## stage_next_deleted_malformed calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner
```

## stage_next_deleted_malformed calls:fg

```diff
^
+gh repo view <root>/origin.git --json nameWithOwner
```

## stage_next_malformed calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner
```

## stage_next_malformed calls:fg

```diff
^
+gh repo view <root>/origin.git --json nameWithOwner
```

## stage_next_patch calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner
```

## stage_next_patch calls:fg

```diff
^
+gh repo view <root>/origin.git --json nameWithOwner
```
