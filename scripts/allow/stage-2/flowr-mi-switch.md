---
story: flowr-mi-switch
kind: stage
---

# flow's merge_ins section runs on the Go, and loses its traceback

The merge_ins section runs as a Go section through flow_report.py, in place of flow_merge_ins.py.
It prints the same lines as before on fx_flow_merge_ins and fx_flow_merge_ins_body.
On fx_flow_merge_ins_fails, the window's one merged row has main_merges ², which str.isdigit takes and int() refuses.
The Python raised there: flow_report.py printed `error: merge_ins: invalid literal for int() with base 10: '²'` under the heading and a traceback on stderr.
The Go section fails through its Input's Fail with the same message, so stdout is the same, and it prints no traceback (P14).
flow's runner still exits 1.
The fixtures are in tests/diff_fixtures_flow_merge_ins.sh.
The traceback is the diff-run job's, from Ubuntu's python3 3.14, whose runpy has run_path at line 287 (a macOS 3.14.7 has it at 294).

## flow_merge_ins_fails stderr

```diff
-Traceback (most recent call last):
-  File "<tree>/bin/lib/flow_report.py", line 71, in <module>
-    runpy.run_path(os.path.join(here, f"flow_{name}.py"), init_globals=dict(ctx), run_name="__main__")
-    ~~~~~~~~~~~~~~^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^
-  File "<frozen runpy>", line 287, in run_path
-  File "<frozen runpy>", line 98, in _run_module_code
-  File "<frozen runpy>", line 88, in _run_code
-  File "<tree>/bin/lib/flow_merge_ins.py", line 120, in <module>
-    prs = {k: r for k, r in last.items() if (r["pr_state"] == "MERGED" or r["merged_at"]) and r["main_merges"].isdigit() and int(r["main_merges"]) > 0}
-                                                                                                                             ~~~^^^^^^^^^^^^^^^^^^
-ValueError: invalid literal for int() with base 10: '²'
```
