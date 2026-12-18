---
story: note-sender-header
kind: fix
---

# A note is headed with the agent that sent it

A note told from a conductor's pane is headed `From conduct-<epic>`, and one from a review agent's pane `From review-<slug>`.
Each of those two tells reads herdr's agent list once more, to see that the agent still holds its pane.
A note from any other pane keeps `From the lead` and makes no new call, so the other note fixtures do not change.

## tell_note_sender file:<root>/proj/.swarm/inbox/conduct-e.md

```diff
^
-From the lead (<time>):
+From conduct-f (<time>):
```

```diff
-From the lead (<time>):
+From review-b1 (<time>):
```

## tell_note_sender calls:fg

```diff
 herdr agent list
 herdr agent list
 herdr agent list
 herdr agent list
+herdr agent list
+herdr agent list
```
