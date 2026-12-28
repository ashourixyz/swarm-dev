---
story: arm-lead-reads-go
kind: stage
---

# A failed read of the protected holds names the read, not the bash arm

The lead's binary read the protected holds through a bash arm of swarm.sh, `_lead-reads`, and now reads them in its own process.
When that read fails, the arm said its own line and the heads pass named the arm; the arm is gone, so the heads pass and the queue each name `protected_holds`.
The poll's exit code, its `wait-failed:` line, the seen file and the line that names the unreadable file are as before.

## lead_prs_holds_unread stderr

```diff
-swarm: _lead-reads holds: protected_holds failed
-swarm: _lead-heads: the heads pass wrote no verdict: _lead-reads holds exited 1
+swarm: _lead-heads: the heads pass wrote no verdict: protected_holds exited 1
```

```diff
-swarm: _lead-reads holds: protected_holds failed
+swarm: _lead-queue: protected_holds exited 1
```
