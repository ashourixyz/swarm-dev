---
story: conduct-go
kind: stage
---

# conduct runs in Go

swarm.sh conduct now runs in the binary (cmd/swarm/conduct.go, internal/conduct's Start), and start_conductor and conduct_brief are gone from bin/lib/build.sh.
Every conduct fixture prints, exits, writes and calls what it did, but for the one here.

- conduct_body runs the binary's conduct alone on a tree with bin/ported/conduct, and `swarm.sh conduct e` on a tree without it, as tests/diff_fixtures_conduct.sh says.
  So only the older tree's run has main around it, and main's `conduct e ok` line in events.tsv is that run's.
  On the newer tree, the build's frame read writes its own line there before the run, so the run writes no events.tsv.

## conduct_body files

```diff
-written <root>/proj/.swarm/events.tsv
```
