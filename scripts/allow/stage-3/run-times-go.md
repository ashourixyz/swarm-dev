---
story: run-times-go
kind: stage
---

# next and status log their run-times row in the binary

swarm.sh next and status each logged a row in .swarm/run-times.tsv from bash (swarm.sh's timed), around the binary's run.
The binary now logs it itself (cmd/swarm/main.go's mainTimed, over internal/runtimes).
Through swarm.sh nothing changes, so fx_run_times and every other fixture that runs next or status that way needs no hunk.

Two fixtures run the binary alone, with no swarm.sh around it, on a project with a .swarm/: run_times_body runs next and status_body runs status.
Before, such a run left no row. Now it leaves one, and run_times_body prints it.

## run_times_body stdout

```diff
-rows 0
+row next
+rows 1
```

## run_times_body files

```diff
^
+written <root>/proj/.swarm/run-times.tsv
```

## run_times_body file:<root>/proj/.swarm/run-times.tsv

```diff
^
+<time>	next	<seconds>	<load>
```

## status_body files

```diff
^
+written <root>/proj/.swarm/run-times.tsv
```

## status_body file:<root>/proj/.swarm/run-times.tsv

```diff
^
+<time>	status	<seconds>	<load>
```
