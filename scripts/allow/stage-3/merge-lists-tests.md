---
story: merge-lists-tests
kind: stage
---

# swarm.sh merge checks a port story's touches before it merges

Before a story PR in this plugin's own repo merges, merge asks whether the PR changes a `tests/` file that its `port: true` story's touches do not list on the base.
merge_readers_code merges such a PR with no clone of that repo beside its project, so the read fails: merge prints one warning and merges as before.

## merge_readers_code stderr

```diff
 swarm: merge: the GraphQL read of ashourixyz/swarm-dev failed (gh: Not Found (HTTP 404)), so polls read it by REST until one succeeds
+warning: merge: cannot tell whether the story's touches list each tests/ file https://github.com/ashourixyz/swarm-dev/pull/7 changes (no repo at <root>/swarm-dev); merge --release checks it again
```
