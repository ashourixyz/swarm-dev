---
story: agent-field-go
kind: stage
---

# own_panes reads tab records with PANE_RECORD

own_panes (bin/lib/agents.sh) now runs the binary's _own-panes entry, which matches each tab record line with internal/handover's PaneRecord, the one Go copy of the record's shape.
own_panes' awk split each line on blanks first, so it took a line with leading blanks; PaneRecord refuses one.
next_pane never writes such a line.
fx_agentnames_body's tab record t holds `  w:5 indented`, so own_panes no longer names w:5.

## agentnames_body stdout

```diff
 w:2
-w:5
 own exit=0
```
