---
story: pg-nopy-refusals
kind: fix
---

# With no python3, the guard hook refuses by word the commands that lose work

When python3 cannot run the guard's check, hooks/merge-guard.sh used to refuse only a call that says merge.
It now also refuses by word, inside a swarm project, the commands that lose work, and an agent's kill by name (cannot_run).
So the two no-python3 fixtures that passed are refused: each exits 2 with one line on stderr, and writes no event line.
`guard_nopy_ls` says no such word and still passes.

## guard_nopy_reset stderr

```diff
^
+merge-guard: python3 is missing, so git reset --hard is refused
```

## guard_nopy_reset exit

```diff
-0
+2
```

## guard_nopy_pkill stderr

```diff
^
+merge-guard: python3 is missing, so an agent's pkill is refused
```

## guard_nopy_pkill exit

```diff
-0
+2
```
