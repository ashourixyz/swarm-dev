---
story: flowr-epic-totals
kind: stage
---

# flow's epic_totals section runs on the Go, and loses its traceback

The epic_totals section runs as a Go section through flow_report.py, in place of flow_epic_totals.py.
It prints the same lines as before on fx_flow_epic_totals, fx_flow_epic_totals_body and fx_flow_epic_totals_none.
On fx_flow_epic_totals_fails, the rows have every column but cost_usd, so the section cannot read a build's cost.
The Python raised a KeyError there: flow_report.py printed `error: epic_totals: 'cost_usd'` under the heading and a traceback on stderr.
The Go section fails through its Input's Fail with the same message, so stdout is the same, and it prints no traceback.
flow still exits 1.
The fixtures are in tests/diff_fixtures_flow_epic_totals.sh.
The traceback is the diff-run job's, from Ubuntu's python3 3.14, whose runpy has run_path at line 287 (a macOS 3.14.7 has it at 294).

## flow_epic_totals_fails stderr

```diff
-Traceback (most recent call last):
-  File "<tree>/bin/lib/flow_report.py", line 71, in <module>
-    runpy.run_path(os.path.join(here, f"flow_{name}.py"), init_globals=dict(ctx), run_name="__main__")
-    ~~~~~~~~~~~~~~^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^
-  File "<frozen runpy>", line 287, in run_path
-  File "<frozen runpy>", line 98, in _run_module_code
-  File "<frozen runpy>", line 88, in _run_code
-  File "<tree>/bin/lib/flow_epic_totals.py", line 39, in <module>
-    print("\t".join([g] + totals(rs)))
-                          ~~~~~~^^^^
-  File "<tree>/bin/lib/flow_epic_totals.py", line 29, in totals
-    return [str(len(rs)), total(rs, "cost_usd", 2, note=True), total(rs, "start_to_pr_min", 0), total(prs, "pr_to_merge_min", 0),
-                          ~~~~~^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^
-  File "<tree>/bin/lib/flow_epic_totals.py", line 20, in total
-    vals = [num(r[col]) for r in rs]
-                ~^^^^^
-KeyError: 'cost_usd'
```
