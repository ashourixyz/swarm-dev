---
story: review-brief-switch
kind: stage
---

# The review brief names its conductor once

The review brief moved to Go (internal/brief's ReviewBrief, the binary's _review-brief).
The bash review_brief ran story_conductor twice, once for its own stop note and again inside review_handoff.
The Go reads the conductor once and passes it to both parts.
For a fix-main story the conductor lookup lists herdr's agents, so review_brief_fix_main now makes that call once, not twice.
The brief itself is the same, byte for byte.

## review_brief_fix_main file:<root>/h/log

```diff
 
-agent
-list
-
```

## review_brief_fix_main calls:fg

```diff
 herdr agent list
-herdr agent list
```

