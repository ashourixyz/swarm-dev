---
story: pg-switch
kind: stage
---

# The guard hook runs the binary's guard, and refuses by word when it cannot run

hooks/merge-guard.sh is now a wrapper that runs the swarm binary's `_guard` on every call, with no python3.
With no python3 on PATH the guard still judges the call in full, so the two no-python3 fixtures that the old hook refused by word are refused with their forms and event lines.
With SWARMDEV_BIN naming no file the guard cannot run, so the hook refuses by word, in one line that names binary_find's cause and the fix, and writes no event line.
That refuses the raw merge and the `git reset --hard` that the old hook's Python judged, and the agent's `pkill` that it passed for want of a binary to ask.
`guard_nopy_ls` and `guard_nobin_ls` say no such word and still pass.

## guard_nopy_reset stderr

```diff
-merge-guard: python3 is missing, so git reset --hard is refused
+merge-guard: blocked (git reset --hard would drop work in the main checkout). It drops f: commit them in a board PR, or back them up with cp.
```

## guard_nopy_reset files

```diff
^
+written <root>/proj/.swarm/events.tsv
```

## guard_nopy_reset file:<root>/proj/.swarm/events.tsv

```diff
^
+<time>	incident	-	-	guard-blocked: git reset --hard would drop work in the main checkout ~~ version=<version>
```

## guard_nopy_pkill stderr

```diff
-merge-guard: python3 is missing, so an agent's pkill is refused
+merge-guard: blocked (pattern-kill). A kill by name, of PID 0 or of a negative PID can hit another session's process: kill by PID, the one you started ($!), or with stop_test_group (tests/test_helpers.sh) in a test.
```

## guard_nopy_pkill files

```diff
^
+written <root>/proj/.swarm/events.tsv
```

## guard_nopy_pkill file:<root>/proj/.swarm/events.tsv

```diff
^
+<time>	incident	-	-	guard-blocked: pattern-kill ~~ slug=x role=code version=<version>
```

## guard_nobin_reset stderr

```diff
-merge-guard: blocked (git reset --hard would drop work in the main checkout). It drops f: commit them in a board PR, or back them up with cp.
+merge-guard: the guard cannot run (SWARMDEV_BIN names '<root>/no-binary', which is not a file), so git reset --hard is refused: set SWARMDEV_BIN to a swarm binary that runs, or unset it
```

## guard_nobin_reset files

```diff
-written <root>/proj/.swarm/events.tsv
```

## guard_nobin_pkill stderr

```diff
^
+merge-guard: the guard cannot run (SWARMDEV_BIN names '<root>/no-binary', which is not a file), so an agent's pkill is refused: set SWARMDEV_BIN to a swarm binary that runs, or unset it
```

## guard_nobin_pkill exit

```diff
-0
+2
```

## guard_nobin_merge stderr

```diff
-merge-guard: blocked (gh pr merge). In a swarm project only `swarm.sh merge <PR URL>`, run alone,
-merges a PR (docs/reference.md § Merging). Text that only mentions a merge, such as a PR body, can go
-through the Write tool or --body "$(cat <<'EOF' ... EOF)".
+merge-guard: the guard cannot run (SWARMDEV_BIN names '<root>/no-binary', which is not a file), so a call that says merge is refused: set SWARMDEV_BIN to a swarm binary that runs, or unset it
```

## guard_nobin_merge files

```diff
-written <root>/proj/.swarm/events.tsv
```
