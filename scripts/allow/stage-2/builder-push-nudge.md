---
story: builder-push-nudge
pr: 1427
kind: fix
---

# codex-review's own line counts the findings of a run that reviewed

codex-review now adds `findings=<n>` to its events.tsv line when codex or the fallback reviewed.
`<n>` counts codex's `- [P<0-3>] ...` finding lines, so wait --lead's `unpushed:` line can tell a clean round.
Each fixture's codex stub prints no finding line, so each line says `findings=0`.
The fixtures are in tests/diff_fixtures_codex.sh.

## codex_declines file:<root>/proj/.swarm/events.tsv

```diff
-<time>	codex-review	main	-	ok ~~ slug=s1 codex=reviewed version=<version>
+<time>	codex-review	main	-	ok ~~ slug=s1 codex=reviewed findings=0 version=<version>
```

## codex_declines_bad_bytes file:<root>/proj/.swarm/events.tsv

```diff
-<time>	codex-review	main	-	ok ~~ slug=s1 codex=reviewed version=<version>
+<time>	codex-review	main	-	ok ~~ slug=s1 codex=reviewed findings=0 version=<version>
```

## codex_declines_empty file:<root>/proj/.swarm/events.tsv

```diff
-<time>	codex-review	main	-	ok ~~ slug=s1 codex=reviewed version=<version>
+<time>	codex-review	main	-	ok ~~ slug=s1 codex=reviewed findings=0 version=<version>
```

## codex_declines_no_file file:<root>/proj/.swarm/events.tsv

```diff
-<time>	codex-review	main	-	ok ~~ slug=s1 codex=reviewed version=<version>
+<time>	codex-review	main	-	ok ~~ slug=s1 codex=reviewed findings=0 version=<version>
```

## codex_declines_no_pr file:<root>/proj/.swarm/events.tsv

```diff
-<time>	codex-review	main	-	ok ~~ slug=s1 codex=reviewed version=<version>
+<time>	codex-review	main	-	ok ~~ slug=s1 codex=reviewed findings=0 version=<version>
```

## codex_declines_other_pr file:<root>/proj/.swarm/events.tsv

```diff
-<time>	codex-review	main	-	ok ~~ slug=s1 codex=reviewed version=<version>
+<time>	codex-review	main	-	ok ~~ slug=s1 codex=reviewed findings=0 version=<version>
```
