---
story: asked-flag
kind: stage
---

# merge takes --asked-file, which its usage and help lines name

`swarm.sh merge --asked-file <file> <PR URL>` reads the user's own words from a file and logs them on the run's `merge` lines.
A merge with no `--asked-file` does what it did, so the only differences are the usage line, on stderr and in the refusal's `events.tsv` line, and the new help line.

## usage stdout

```diff
 #   swarm.sh merge --lead [--head <sha>] <pr-url>           merge a green PR the lead opened that no story or epic lists, under merge = agent alone, as the lead's own: held as a story PR is for a protected path and dropped base lines, and as a board PR is for a costs: line; refused when it is on a story/<slug> branch, or when its base has code its head lacks; it waits for CI on the merge commit, with no reconcile
+#   swarm.sh merge --asked-file <file> [--head <sha>] <pr-url>  from the lead's own pane, never a conductor's or a review agent's: merge a PR the user asked for, their own words read from <file> (- for stdin) and logged in the asked= field of the run's merge lines; it goes with none of --board, --lead and --release
```

## merge_usage stderr

```diff
-swarm: merge: usage: swarm.sh merge [--board|--lead|--release [--upgrade]] [--head <sha>] <pr-url>
+swarm: merge: usage: swarm.sh merge [--board|--lead|--release [--upgrade]|--asked-file <file>] [--head <sha>] <pr-url>
```

## merge_usage file:<root>/proj/.swarm/events.tsv

```diff
-<time>	merge	https://github.com/o/r/pull/7	-	usage: swarm.sh merge [--board|--lead|--release [--upgrade]] [--head <sha>] <pr-url> ~~ version=<version>
+<time>	merge	https://github.com/o/r/pull/7	-	usage: swarm.sh merge [--board|--lead|--release [--upgrade]|--asked-file <file>] [--head <sha>] <pr-url> ~~ version=<version>
```
