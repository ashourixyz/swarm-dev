---
story: close-pane-gone
pr: 1656
kind: fix
---

# close treats a pane herdr no longer has as closed

close_pane (bin/lib/lifecycle.sh) now closes a pane through the binary's `_pane-gone` entry.
When herdr answers the close with `pane_not_found`, the pane is gone, so the close goes on as for a closed pane.
Its tab record goes, the pane-closed line is logged ok, and close says the pane was already gone.
The base refused the close as still open and kept the record, so a later close refused it again.
The fixtures are in tests/diff_fixtures_close_pane.sh.
A close that fails any other way is the same refusal as before, which fixture close_pane_open checks.

## close_pane_gone stdout

```diff
-not closed: cpg's pane is still open, so nothing was counted or cleared; close it again once herdr answers
+closed pane cpg: herdr had no pane w:p40 any more, so only its record went
```

## close_pane_gone stderr

```diff
-swarm: could not close pane cpg (w:p40): it is still open, and its tab record keeps it
```

## close_pane_gone files

```diff
^
+deleted <root>/proj/.swarm/state/cpg
```

## close_pane_gone file:<root>/proj/.swarm/events.tsv

```diff
^
+<time>	pane-closed	cpg	w:lead	ok ~~ pane=w:p40 version=<version>
```
